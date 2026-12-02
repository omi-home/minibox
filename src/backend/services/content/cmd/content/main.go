// Command content chạy service content bản Go (composition root, spec §5.1): `--migrate` chạy migration bằng role migrator
// (MINIBOX_MIGRATOR_CONNECTION) rồi thoát; mặc định phục vụ HTTP API ở :8080 tới khi nhận SIGINT/SIGTERM.
//
// Cấu hình (biến môi trường, hoặc file Docker secret /run/secrets/<TÊN> khi biến trống): DATABASE_URL (role content_app),
// JWT_ISSUER (URL identity), MINIBOX_ENVIRONMENT, STORAGE_SERVICE_URL (S3 nội bộ), STORAGE_PUBLIC_URL (tuỳ chọn, địa chỉ trình
// duyệt PUT presigned), STORAGE_ACCESS_KEY, STORAGE_SECRET_KEY, CLAMAV_ADDRESS (host:port clamd; trống chỉ được ở dev).
//
// Worker nền kiểm + xử lý ảnh (libvips) chạy cùng tiến trình; binary build không có -tags vips chỉ khởi động được ở dev (bộ
// xử lý giả). Service không phát sự kiện ra ngoài nên không có outbox/RabbitMQ.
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
	"minibox/services/content/internal/consumer"
	"minibox/services/content/internal/integrations/imaging"
	"minibox/services/content/internal/integrations/malware"
	"minibox/services/content/internal/integrations/storage"
	"minibox/services/content/internal/store"
)

const (
	serviceName     = "content"
	listenAddress   = ":8080"
	shutdownTimeout = 20 * time.Second
	// processingInterval là chu kỳ quét ảnh chờ xử lý khi hết việc.
	processingInterval = 2 * time.Second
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
	environment := strings.ToLower(os.Getenv("MINIBOX_ENVIRONMENT"))
	shutdownTracing, err := otelx.Setup(ctx, serviceName, environment)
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
	scanner, err := malwareScanner(environment)
	if err != nil {
		return err
	}
	processor, err := imageProcessor(environment)
	if err != nil {
		return err
	}
	media := newMedia(pool, objects, scanner, processor)
	// ponytail: goroutine nền không được chờ khi tắt (cùng finding 595.33/595.67); pool.Close có thể chạy trước lượt cuối.
	go consumer.NewProcessingWorker(media, processingInterval).Run(ctx)
	apiHandler, err := newAPI(pool, authn.Middleware(verifier), media)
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

// malwareScanner trả ClamAV theo CLAMAV_ADDRESS; trống thì chỉ môi trường dev được dùng bộ quét giả (spec §7.3), môi trường khác
// từ chối khởi động.
func malwareScanner(environment string) (app.MalwareScanner, error) {
	if address := os.Getenv("CLAMAV_ADDRESS"); address != "" {
		return malware.ClamAV{Address: address}, nil
	}
	if isDevelopment(environment) {
		slog.Warn("thiếu CLAMAV_ADDRESS: dùng bộ quét giả (chỉ nhận EICAR)", "service", serviceName)
		return malware.Fake{}, nil
	}
	return nil, errors.New("thiếu cấu hình CLAMAV_ADDRESS; bộ quét giả chỉ dùng ở môi trường dev")
}

// imageProcessor trả bộ xử lý libvips; binary build không có libvips thì chỉ môi trường dev được dùng bộ xử lý giả.
func imageProcessor(environment string) (app.MediaImageProcessor, error) {
	processor, err := imaging.NewVips()
	if err == nil {
		return processor, nil
	}
	if isDevelopment(environment) {
		slog.Warn("không có libvips: dùng bộ xử lý ảnh giả", "service", serviceName, "error", err)
		return imaging.Fake{}, nil
	}
	return nil, err
}

func isDevelopment(environment string) bool {
	return environment == "dev" || environment == "development"
}

// newMedia ghép handler ảnh (API và worker xử lý nền dùng chung) trên pool, kho object, bộ quét và bộ xử lý ảnh.
func newMedia(pool *pgxpool.Pool, objects *storage.Storage, scanner app.MalwareScanner, processor app.MediaImageProcessor) *command.Media {
	return command.NewMedia(command.MediaPorts{UnitOfWork: uow.New(pool), Images: store.MediaImageRepository{}, Signer: objects,
		Storage: objects, Scanner: scanner, Processor: processor, Now: time.Now})
}

// newAPI ghép app → api trên pool (role content_app); authenticate ghi người gọi vào ctx (authn.Middleware ở production,
// giả lập trong test) và chạy trước guard của từng route.
func newAPI(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, media *command.Media) (http.Handler, error) {
	server := api.NewServer(media, query.NewMedia(store.NewReader(pool)))
	handler, err := server.Handler(uow.New(pool))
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
