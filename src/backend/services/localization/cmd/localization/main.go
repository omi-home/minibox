// Command localization chạy service localization (ngôn ngữ, chuỗi giao diện, tiền tệ hiển thị; composition root, spec §5.1):
// `--migrate` chạy migration bằng role migrator (MINIBOX_MIGRATOR_CONNECTION) rồi thoát; mặc định phục vụ HTTP API ở :8080 và
// chạy relay outbox (localization.LocaleChanged.v1, localization.MessagesPublished.v1) tới khi nhận SIGINT/SIGTERM.
//
// Cấu hình (biến môi trường, hoặc file Docker secret /run/secrets/<TÊN> khi biến trống): DATABASE_URL (role localization_app),
// RABBITMQ_URL, JWT_ISSUER (URL identity), MINIBOX_ENVIRONMENT.
package main

import (
	"context"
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

	"github.com/jackc/pgx/v5/pgxpool"

	database "minibox/database/schemas/localization"
	"minibox/pkg/authn"
	"minibox/pkg/httpx"
	"minibox/pkg/migrate"
	"minibox/pkg/otelx"
	"minibox/pkg/outbox"
	"minibox/pkg/uow"
	"minibox/services/localization/internal/api"
	"minibox/services/localization/internal/app/command"
	"minibox/services/localization/internal/app/query"
	"minibox/services/localization/internal/store"
)

const (
	serviceName     = "localization"
	listenAddress   = ":8080"
	shutdownTimeout = 20 * time.Second
)

func main() {
	if code, ok := migrate.RunIfRequested(os.Args[1:], serviceName, database.Scripts); ok {
		os.Exit(code)
	}
	if err := run(); err != nil {
		slog.Error("service dừng vì lỗi", "service", serviceName, "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownTracing, err := otelx.Setup(ctx, serviceName, os.Getenv("MINIBOX_ENVIRONMENT"))
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	databaseURL, err := setting("DATABASE_URL")
	if err != nil {
		return err
	}
	rabbitURL, err := setting("RABBITMQ_URL")
	if err != nil {
		return err
	}
	issuer, err := setting("JWT_ISSUER")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("kết nối database: %w", err)
	}
	defer pool.Close()
	verifier, err := authn.NewVerifier(issuer)
	if err != nil {
		return err
	}
	apiHandler, err := newAPI(pool, authn.Middleware(verifier))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	httpx.Health(mux, map[string]httpx.ReadinessCheck{"database": pool.Ping})
	mux.Handle("/", apiHandler)
	server := &http.Server{Addr: listenAddress, Handler: httpx.Recover(otelx.HTTP(mux, serviceName)), ReadHeaderTimeout: 10 * time.Second}

	publisher := outbox.NewAMQPPublisher(rabbitURL)
	defer publisher.Close()
	go outbox.NewRelay(pool, publisher).Run(ctx)

	go func() {
		<-ctx.Done()
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = server.Shutdown(shutdownContext)
	}()
	slog.InfoContext(ctx, "service sẵn sàng", "service", serviceName, "address", listenAddress)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newAPI ghép port → app → api trên pool (role <svc>_app); authenticate ghi người gọi vào ctx (authn.Middleware ở production,
// giả lập trong test) và chạy trước guard của từng route.
func newAPI(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler) (http.Handler, error) {
	unitOfWork := uow.New(pool)
	locales, messages, events := store.LocaleRepository{}, store.UIMessageRepository{}, store.OutboxPublisher{}
	reader := store.NewReader(pool)
	server := api.NewServer(
		command.NewCreateLocale(unitOfWork, locales, events),
		command.NewUpdateLocale(unitOfWork, locales, events),
		command.NewSaveMessageDraft(unitOfWork, messages, locales),
		command.NewPublishMessages(unitOfWork, messages, events),
		query.NewLocales(reader),
		query.NewMessages(reader),
	)
	handler, err := server.Handler(unitOfWork)
	if err != nil {
		return nil, err
	}
	return authenticate(handler), nil
}

// setting đọc cấu hình name từ biến môi trường, trống thì từ file Docker secret /run/secrets/<name>; thiếu cả hai là lỗi.
// ponytail: mỗi service chép hàm này; tách vào pkg khi cấu hình phức tạp hơn chuỗi.
func setting(name string) (string, error) {
	if value := os.Getenv(name); value != "" {
		return value, nil
	}
	content, err := os.ReadFile(filepath.Join("/run/secrets", name))
	if err != nil {
		return "", fmt.Errorf("thiếu cấu hình %s (biến môi trường hoặc /run/secrets/%s)", name, name)
	}
	return strings.TrimSpace(string(content)), nil
}
