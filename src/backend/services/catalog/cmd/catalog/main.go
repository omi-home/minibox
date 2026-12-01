// Command catalog chạy service catalog bản Go (composition root, spec §5.1): `--migrate` chạy migration bằng role migrator
// (MINIBOX_MIGRATOR_CONNECTION) rồi thoát; mặc định phục vụ HTTP API ở :8080, chạy relay outbox (catalog.VariantChanged.v1),
// consumer localization.LocaleChanged.v1 (bản sao locale) và worker kiểm upload quarantine tới khi nhận SIGINT/SIGTERM.
//
// Cấu hình (biến môi trường, hoặc file Docker secret /run/secrets/<TÊN> khi biến trống): DATABASE_URL (role catalog_app),
// RABBITMQ_URL, JWT_ISSUER (URL identity), MINIBOX_ENVIRONMENT, STORAGE_SERVICE_URL (S3 nội bộ), STORAGE_PUBLIC_URL (tuỳ chọn,
// địa chỉ trình duyệt PUT presigned), STORAGE_ACCESS_KEY, STORAGE_SECRET_KEY, CLAMAV_ADDRESS (host:port clamd; trống chỉ được ở
// môi trường dev, khi đó dùng bộ quét giả nhận EICAR).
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
	"minibox/pkg/inbox"
	"minibox/pkg/migrate"
	"minibox/pkg/otelx"
	"minibox/pkg/outbox"
	"minibox/pkg/uow"
	"minibox/services/catalog/internal/api"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/app/command"
	"minibox/services/catalog/internal/app/query"
	"minibox/services/catalog/internal/consumer"
	"minibox/services/catalog/internal/integrations/barcode"
	"minibox/services/catalog/internal/integrations/malware"
	"minibox/services/catalog/internal/integrations/storage"
	"minibox/services/catalog/internal/store"
	localization "minibox/services/localization/contracts"
)

const (
	serviceName     = "catalog"
	listenAddress   = ":8080"
	shutdownTimeout = 20 * time.Second
	maxBodyBytes    = 4 << 20
	// inspectionInterval là chu kỳ worker quét upload chờ kiểm khi hết việc.
	inspectionInterval = 2 * time.Second
	// localeQueue là queue bền nhận localization.LocaleChanged.v1. Tên mới (không dùng lại queue Wolverine
	// catalog.localization.LocaleChanged.v1 vì khác tham số dead-letter); queue cũ xoá tay sau khi chuyển (docs/deploy.md).
	localeQueue = "catalog.locale-changed"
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
	objects, err := objectStorage()
	if err != nil {
		return err
	}
	scanner, err := malwareScanner(environment)
	if err != nil {
		return err
	}
	uploads := newUploads(pool, objects, scanner)
	publisher := outbox.NewAMQPPublisher(rabbitURL)
	defer publisher.Close()
	// ponytail: goroutine nền không được chờ khi tắt (finding 595.33/595.67); pool.Close có thể chạy trước lượt cuối của chúng.
	go outbox.NewRelay(pool, publisher).Run(ctx)
	go inbox.NewConsumer(rabbitURL, localeQueue, []string{localization.LocaleChangedType}, uow.New(pool), consumer.LocaleChanged(newLocales(pool))).Run(ctx)
	go consumer.NewInspectionWorker(uploads, inspectionInterval).Run(ctx)
	apiHandler, err := newAPI(pool, authn.Middleware(verifier), uploads)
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
	if environment == "dev" || environment == "development" {
		slog.Warn("thiếu CLAMAV_ADDRESS: dùng bộ quét giả (chỉ nhận EICAR)", "service", serviceName)
		return malware.Fake{}, nil
	}
	return nil, errors.New("thiếu cấu hình CLAMAV_ADDRESS; bộ quét giả chỉ dùng ở môi trường dev")
}

// newUploads ghép handler upload (API và worker kiểm nền dùng chung) trên pool, kho object và bộ quét.
func newUploads(pool *pgxpool.Pool, objects *storage.Storage, scanner app.MalwareScanner) *command.Uploads {
	return command.NewUploads(command.UploadPorts{UnitOfWork: uow.New(pool), Uploads: store.UploadRepository{}, Signer: objects, Storage: objects,
		Scanner: scanner, Now: time.Now})
}

// newLocales ghép lệnh ghi bản sao locale (consumer localization.LocaleChanged.v1) trên pool.
func newLocales(pool *pgxpool.Pool) *command.Locales {
	return command.NewLocales(uow.New(pool), store.LocaleReplicaRepository{})
}

// newAPI ghép port → app → api trên pool (role catalog_app); authenticate ghi người gọi vào ctx (authn.Middleware ở production,
// giả lập trong test) và chạy trước guard của từng route.
func newAPI(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, uploads *command.Uploads) (http.Handler, error) {
	unitOfWork := uow.New(pool)
	reader := store.NewReader(pool)
	server := api.NewServer(api.Handlers{
		CategoryCommands:    command.NewCategories(unitOfWork, store.CategoryRepository{}, time.Now),
		TaxonCommands:       command.NewTaxa(unitOfWork, store.TaxonRepository{}, time.Now),
		ProductTypeCommands: command.NewProductTypes(unitOfWork, store.ProductTypeRepository{}, time.Now),
		ProductCommands: command.NewProducts(command.ProductPorts{UnitOfWork: unitOfWork, Products: store.ProductRepository{},
			Revisions: store.ProductRevisionRepository{}, Types: store.ProductTypeRepository{}, Categories: store.CategoryRepository{},
			Taxa: store.TaxonRepository{}, Evidence: store.ProductEvidence{}, Files: store.DigitalFileRepository{}, Events: store.OutboxPublisher{}, Now: time.Now}),
		UploadCommands: uploads,
		DigitalFileCommands: command.NewDigitalFiles(command.DigitalFilePorts{UnitOfWork: unitOfWork, Files: store.DigitalFileRepository{},
			Products: store.ProductRepository{}, Uploads: store.UploadRepository{}, Evidence: store.ProductEvidence{}, Now: time.Now}),
		GalleryCommands:    command.NewGalleries(unitOfWork, store.ProductRepository{}, store.GalleryRepository{}),
		CategoryQueries:    query.NewCategories(reader),
		TaxonQueries:       query.NewTaxa(reader),
		ProductTypeQueries: query.NewProductTypes(reader),
		ProductQueries:     query.NewProducts(reader, barcode.Renderer{}),
		FileQueries:        query.NewFiles(reader),
		GalleryQueries:     query.NewGalleries(reader),
		StorefrontQueries:  query.NewStorefront(reader),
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
