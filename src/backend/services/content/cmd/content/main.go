// Command content chạy service content bản Go (composition root, spec §5.1): `--migrate` chạy migration bằng role migrator
// (MINIBOX_MIGRATOR_CONNECTION) rồi thoát; mặc định phục vụ HTTP API ở :8080 tới khi nhận SIGINT/SIGTERM.
//
// Cấu hình (biến môi trường, hoặc file Docker secret /run/secrets/<TÊN> khi biến trống): DATABASE_URL (role content_app),
// JWT_ISSUER (URL identity), MINIBOX_ENVIRONMENT, STORAGE_SERVICE_URL (S3 nội bộ), STORAGE_PUBLIC_URL (tuỳ chọn, địa chỉ trình
// duyệt PUT presigned), STORAGE_ACCESS_KEY, STORAGE_SECRET_KEY.
//
// Port theo phần (#609): bản này có luồng xin presigned PUT, báo xong và xem ảnh; kiểm + xử lý ảnh nền (govips), outbox và
// chuyển compose sang bản Go ở phần 2.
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

	database "minibox/database/schemas/content"
	"minibox/pkg/authn"
	"minibox/pkg/httpx"
	"minibox/pkg/migrate"
	"minibox/pkg/otelx"
	"minibox/pkg/uow"
	"minibox/services/content/internal/api"
	"minibox/services/content/internal/app"
	"minibox/services/content/internal/app/command"
	"minibox/services/content/internal/app/query"
	"minibox/services/content/internal/integrations/storage"
	"minibox/services/content/internal/store"
)

const (
	serviceName     = "content"
	listenAddress   = ":8080"
	shutdownTimeout = 20 * time.Second
	// maxBodyBytes giới hạn thân request: thân lớn nhất hợp lệ là yêu cầu presigned PUT (tên file ≤ 255 ký tự).
	maxBodyBytes = 64 << 10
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
	shutdownTracing, err := otelx.Setup(ctx, serviceName, strings.ToLower(os.Getenv("MINIBOX_ENVIRONMENT")))
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	databaseURL, err := setting("DATABASE_URL")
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
	objects, err := objectStorage()
	if err != nil {
		return err
	}
	apiHandler, err := newAPI(pool, authn.Middleware(verifier), objects)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	httpx.Health(mux, map[string]httpx.ReadinessCheck{"database": pool.Ping})
	mux.Handle("/", apiHandler)
	server := &http.Server{Addr: listenAddress, Handler: httpx.Recover(otelx.HTTP(http.MaxBytesHandler(mux, maxBodyBytes), serviceName)),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second}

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

// objectStorage dựng adapter S3 từ cấu hình STORAGE_*.
func objectStorage() (*storage.Storage, error) {
	config := storage.Config{PublicURL: os.Getenv("STORAGE_PUBLIC_URL")}
	for name, target := range map[string]*string{"STORAGE_SERVICE_URL": &config.ServiceURL, "STORAGE_ACCESS_KEY": &config.AccessKey,
		"STORAGE_SECRET_KEY": &config.SecretKey} {
		value, err := setting(name)
		if err != nil {
			return nil, err
		}
		*target = value
	}
	return storage.New(config)
}

// newAPI ghép port → app → api trên pool (role content_app); authenticate ghi người gọi vào ctx (authn.Middleware ở production,
// giả lập trong test) và chạy trước guard của từng route.
func newAPI(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, signer app.UploadSigner) (http.Handler, error) {
	unitOfWork := uow.New(pool)
	server := api.NewServer(
		command.NewMedia(unitOfWork, store.MediaImageRepository{}, signer, time.Now),
		query.NewMedia(store.NewReader(pool)),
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
