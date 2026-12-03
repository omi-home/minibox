// Command bff-shop chạy BFF của app shop (composition root, spec §1.1, §5.1): phục vụ /api/* ở BFF_ADDRESS (mặc định :8080)
// tới khi nhận SIGINT/SIGTERM. Caddy định tuyến shop.<domain>/api/* tới đây; Next shop gọi qua mạng nội bộ.
//
// Cấu hình (biến môi trường, hoặc file Docker secret /run/secrets/<TÊN> khi biến trống): IDENTITY_URL, LOCALIZATION_URL, CATALOG_URL,
// CONTENT_URL (URL nội bộ của service), SHOP_ORIGIN (origin công khai của app shop: kiểm Origin chống CSRF, redirect URI OAuth), SHOP_SESSION_KEY
// (base64 32 byte, khoá cookie; ở staging/production chỉ đọc từ Docker secret), SHOP_OAUTH_GOOGLE_CLIENT_ID,
// SHOP_OAUTH_FACEBOOK_CLIENT_ID (rỗng = tắt provider), SHOP_OAUTH_FAKE=1 (provider giả cho dev/e2e, production từ chối),
// MESSAGES_CACHE_TTL (thời gian Go, mặc định 1m; e2e đặt 1ms để thấy ngay chuỗi vừa xuất bản), MINIBOX_ENVIRONMENT.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"minibox/bff/shop/internal/api"
	"minibox/bff/shop/internal/clients/catalog"
	"minibox/bff/shop/internal/clients/content"
	"minibox/bff/shop/internal/clients/identity"
	"minibox/bff/shop/internal/clients/localization"
	"minibox/bff/shop/internal/integrations/messages"
	"minibox/pkg/httpx"
	"minibox/pkg/otelx"
)

const (
	serviceName      = "bff-shop"
	shutdownTimeout  = 20 * time.Second
	secretDirectory  = "/run/secrets"
	messagesCacheTTL = time.Minute
	upstreamTimeout  = 15 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("service dừng vì lỗi", "service", serviceName, "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	environment := strings.ToLower(os.Getenv("MINIBOX_ENVIRONMENT"))
	shutdownTracing, err := otelx.Setup(ctx, serviceName, environment)
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	handler, err := newHandler(environment)
	if err != nil {
		return err
	}
	address := optionalSetting("BFF_ADDRESS", ":8080")
	server := &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = server.Shutdown(shutdownContext)
	}()
	slog.InfoContext(ctx, "service sẵn sàng", "service", serviceName, "address", address)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newHandler ghép client service → cache chuỗi → api theo cấu hình của môi trường environment.
func newHandler(environment string) (http.Handler, error) {
	identityURL, err := setting("IDENTITY_URL")
	if err != nil {
		return nil, err
	}
	localizationURL, err := setting("LOCALIZATION_URL")
	if err != nil {
		return nil, err
	}
	catalogURL, err := setting("CATALOG_URL")
	if err != nil {
		return nil, err
	}
	contentURL, err := setting("CONTENT_URL")
	if err != nil {
		return nil, err
	}
	origin, err := setting("SHOP_ORIGIN")
	if err != nil {
		return nil, err
	}
	var encodedKey string
	if environment == "production" || environment == "staging" {
		encodedKey, err = secretFile("SHOP_SESSION_KEY")
	} else {
		encodedKey, err = setting("SHOP_SESSION_KEY")
	}
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil {
		return nil, fmt.Errorf("SHOP_SESSION_KEY không phải base64: %w", err)
	}
	sealer, err := api.NewSealer(key)
	if err != nil {
		return nil, err
	}
	// Transport otelhttp gắn traceparent để trace nối sang service.
	httpClient := &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport), Timeout: upstreamTimeout}
	identityClient, err := identity.NewClientWithResponses(identityURL, identity.WithHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}
	localizationClient, err := localization.NewClientWithResponses(localizationURL, localization.WithHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}
	catalogClient, err := catalog.NewClientWithResponses(catalogURL, catalog.WithHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}
	contentClient, err := content.NewClientWithResponses(contentURL, content.WithHTTPClient(httpClient))
	if err != nil {
		return nil, err
	}
	cacheTTL, err := time.ParseDuration(optionalSetting("MESSAGES_CACHE_TTL", messagesCacheTTL.String()))
	if err != nil {
		return nil, fmt.Errorf("MESSAGES_CACHE_TTL: %w", err)
	}
	oauth := api.OAuthConfig{
		GoogleClientID:   optionalSetting("SHOP_OAUTH_GOOGLE_CLIENT_ID", ""),
		FacebookClientID: optionalSetting("SHOP_OAUTH_FACEBOOK_CLIENT_ID", ""),
		Fake:             optionalSetting("SHOP_OAUTH_FAKE", "") == "1",
	}
	if oauth.Fake && environment == "production" {
		return nil, errors.New("SHOP_OAUTH_FAKE không được bật ở production")
	}
	now := func() time.Time { return time.Now().UTC() }
	apiHandler, err := api.NewServer(api.Config{
		Identity: identityClient, Catalog: catalogClient, Content: contentClient, Localization: localizationClient, Messages: messages.NewCache(localizationClient, cacheTTL, now),
		Sealer: sealer, Origin: strings.TrimRight(origin, "/"), OAuth: oauth, Now: now,
	}).Handler()
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	httpx.Health(mux, nil)
	mux.Handle("/api/", apiHandler)
	return httpx.Recover(otelx.HTTP(mux, serviceName)), nil
}

// setting đọc cấu hình name từ biến môi trường, trống thì từ file Docker secret /run/secrets/<name>; thiếu cả hai là lỗi.
// ponytail: mỗi service chép hàm này; tách vào pkg khi cấu hình phức tạp hơn chuỗi.
func setting(name string) (string, error) {
	if value := os.Getenv(name); value != "" {
		return value, nil
	}
	return secretFile(name)
}

// secretFile đọc cấu hình name chỉ từ file Docker secret (không nhận biến môi trường: lộ qua docker inspect, /proc).
func secretFile(name string) (string, error) {
	content, err := os.ReadFile(filepath.Join(secretDirectory, name))
	if err != nil {
		return "", fmt.Errorf("thiếu cấu hình %s (/run/secrets/%s)", name, name)
	}
	return strings.TrimSpace(string(content)), nil
}

// optionalSetting đọc cấu hình name (biến môi trường hoặc secret), thiếu thì dùng fallback.
func optionalSetting(name, fallback string) string {
	if value, err := setting(name); err == nil && value != "" {
		return value
	}
	return fallback
}
