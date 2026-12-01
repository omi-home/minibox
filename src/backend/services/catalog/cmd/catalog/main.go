// Command catalog chạy service catalog bản Go (composition root, spec §5.1): `--migrate` chạy migration bằng role migrator
// (MINIBOX_MIGRATOR_CONNECTION) rồi thoát; mặc định phục vụ HTTP API ở :8080 tới khi nhận SIGINT/SIGTERM.
// Port theo phần (#608 → #624): bản này có danh mục, bộ sưu tập/thẻ, nhóm sản phẩm, sản phẩm và biến thể (#622); chưa
// phát/nhận sự kiện nên chưa chạy relay outbox (bảng outbox thay Wolverine và catalog.VariantChanged.v1 thêm ở #624, khi compose
// chuyển sang bản Go).
//
// Cấu hình (biến môi trường, hoặc file Docker secret /run/secrets/<TÊN> khi biến trống): DATABASE_URL (role catalog_app),
// JWT_ISSUER (URL identity), MINIBOX_ENVIRONMENT.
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

	database "minibox/database/schemas/catalog"
	"minibox/pkg/authn"
	"minibox/pkg/httpx"
	"minibox/pkg/migrate"
	"minibox/pkg/otelx"
	"minibox/pkg/uow"
	"minibox/services/catalog/internal/api"
	"minibox/services/catalog/internal/app/command"
	"minibox/services/catalog/internal/app/query"
	"minibox/services/catalog/internal/integrations/barcode"
	"minibox/services/catalog/internal/store"
)

const (
	serviceName     = "catalog"
	listenAddress   = ":8080"
	shutdownTimeout = 20 * time.Second
	maxBodyBytes    = 4 << 20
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
	// Giới hạn thân request và thời gian đọc (finding 595.50): thân lớn nhất hợp lệ là sản phẩm 50 bản dịch kèm mô tả dài.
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

// newAPI ghép port → app → api trên pool (role catalog_app); authenticate ghi người gọi vào ctx (authn.Middleware ở production,
// giả lập trong test) và chạy trước guard của từng route.
func newAPI(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler) (http.Handler, error) {
	unitOfWork := uow.New(pool)
	reader := store.NewReader(pool)
	server := api.NewServer(api.Handlers{
		CategoryCommands:    command.NewCategories(unitOfWork, store.CategoryRepository{}, time.Now),
		TaxonCommands:       command.NewTaxa(unitOfWork, store.TaxonRepository{}, time.Now),
		ProductTypeCommands: command.NewProductTypes(unitOfWork, store.ProductTypeRepository{}, time.Now),
		ProductCommands: command.NewProducts(command.ProductPorts{UnitOfWork: unitOfWork, Products: store.ProductRepository{},
			Revisions: store.ProductRevisionRepository{}, Types: store.ProductTypeRepository{}, Categories: store.CategoryRepository{},
			Taxa: store.TaxonRepository{}, Evidence: store.ProductEvidence{}, Now: time.Now}),
		CategoryQueries:    query.NewCategories(reader),
		TaxonQueries:       query.NewTaxa(reader),
		ProductTypeQueries: query.NewProductTypes(reader),
		ProductQueries:     query.NewProducts(reader, barcode.Renderer{}),
	})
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
