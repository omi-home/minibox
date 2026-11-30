// Command sample chạy service sample (composition root, spec §5.1): `--migrate` chạy migration bằng role migrator rồi
// thoát; mặc định phục vụ HTTP API ở :8080 và chạy relay outbox tới khi nhận SIGINT/SIGTERM.
//
// Cấu hình (biến môi trường, hoặc file Docker secret /run/secrets/<TÊN> khi biến trống): DATABASE_URL (role sample_app),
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

	"minibox/pkg/authn"
	"minibox/pkg/httpx"
	"minibox/pkg/migrate"
	"minibox/pkg/otelx"
	"minibox/pkg/outbox"
	"minibox/pkg/uow"
	database "minibox/templates/service/database"
	"minibox/templates/service/internal/api"
	"minibox/templates/service/internal/app/command"
	"minibox/templates/service/internal/app/query"
	"minibox/templates/service/internal/store"
)

const (
	serviceName     = "sample"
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
	samples := store.SampleRepository{}
	server := api.NewServer(
		command.NewCreateSample(unitOfWork, samples, store.OutboxPublisher{}),
		command.NewRenameSample(unitOfWork, samples),
		query.NewGetSample(store.NewReader(pool)),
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
