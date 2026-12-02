// Package app là tầng ứng dụng của service catalog: command/ (đổi trạng thái qua aggregate + UnitOfWork) và query/ (đọc
// chiếu thẳng DTO). Gói này khai port do app cần; tầng store cài đặt. Không pgx/HTTP/JWT trong chữ ký (spec §5.1).
package app

import (
	"context"
	"io"
	"time"

	"minibox/services/catalog/internal/domain"
)

// Quyền của service catalog (seed ở services/identity/database: catalog.product.manage từ migration 0007, còn lại 0014);
// kiểm trên route bằng authz.Permission và trong handler bằng authz.Ensure. Quyền của catalog không có phạm vi dữ liệu.
const (
	// PermissionCategoryManage: tạo/sửa/di chuyển/xóa mềm danh mục.
	PermissionCategoryManage = "catalog.category.manage"
	// PermissionCollectionManage: quản lý bộ sưu tập và thẻ.
	PermissionCollectionManage = "catalog.collection.manage"
	// PermissionAttributeManage: quản lý nhóm sản phẩm và bộ thuộc tính.
	PermissionAttributeManage = "catalog.attribute.manage"
	// PermissionProductManage: tạo/sửa/xem sản phẩm, biến thể, hồ sơ an toàn.
	PermissionProductManage = "catalog.product.manage"
	// PermissionProductSubmit: gửi duyệt sản phẩm và bản sửa.
	PermissionProductSubmit = "catalog.product.submit"
	// PermissionProductApprove: duyệt/từ chối/tạm dừng/mở bán/lưu trữ sản phẩm và bản sửa.
	PermissionProductApprove = "catalog.product.approve"
	// PermissionPriceWrite: đặt giá bán, cấu phần chi phí và xem lịch sử giá/chi phí.
	PermissionPriceWrite = "catalog.price.write"
	// PermissionFileManage: tải lên file in/tệp căn cứ, quản lý file số, nguồn quyền và giấy phép bán.
	PermissionFileManage = "catalog.file.manage"
)

// Clock trả thời điểm hiện tại; cmd truyền time.Now, test truyền đồng hồ giả.
type Clock func() time.Time

// UnitOfWork chạy work trong một transaction (uow.UnitOfWork thoả); repository và audit trong work dùng chung transaction
// qua ctx, commit một lần khi work trả nil.
type UnitOfWork interface {
	Do(ctx context.Context, work func(ctx context.Context) error) error
}

// EventPublisher ghi sự kiện tích hợp (struct trong contracts) để gửi sau khi transaction commit (outbox); gọi trong
// UnitOfWork.Do.
type EventPublisher interface {
	Publish(ctx context.Context, messageType string, event any) error
}

// LocaleReplicaWriter ghi đè bản sao một locale của localization (bảng locale_replica) theo Code; gọi trong UnitOfWork.Do.
type LocaleReplicaWriter interface {
	Upsert(ctx context.Context, replica domain.LocaleReplicaRecord) error
}

// CategoryNode là vị trí một danh mục trong cây, đọc khi đã khoá cây; ParentID rỗng = gốc.
type CategoryNode struct {
	ID       string
	ParentID string
	Archived bool
}

// CategoryRepository lưu aggregate Category; mọi method chạy trong UnitOfWork.Do.
type CategoryRepository interface {
	// LockTree khoá tuần tự mọi thay đổi cấu trúc cây tới hết transaction rồi trả vị trí của mọi danh mục (kể cả đã xóa).
	// Khoá để hai lệnh song song (A vào B và B vào A, hoặc thêm con vào danh mục đang bị xóa) không cùng lọt kiểm.
	LockTree(ctx context.Context) ([]CategoryNode, error)
	// GetForUpdate tải và khoá danh mục tới hết transaction; trả domain.ErrCategoryNotFound nếu không có.
	GetForUpdate(ctx context.Context, id string) (*domain.Category, error)
	// AnySlugTaken báo có slug nào trong texts đã được danh mục khác categoryID dùng ở cùng locale.
	AnySlugTaken(ctx context.Context, categoryID string, texts []domain.Translation) (bool, error)
	// Add lưu danh mục mới.
	Add(ctx context.Context, category *domain.Category) error
	// Update lưu danh mục đã tải nếu version trong DB vẫn bằng category.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, category *domain.Category) error
}

// TaxonRepository lưu aggregate Taxon; mọi method chạy trong UnitOfWork.Do.
type TaxonRepository interface {
	// GetForUpdate tải và khoá taxon tới hết transaction; trả domain.ErrTaxonNotFound nếu không có.
	GetForUpdate(ctx context.Context, id string) (*domain.Taxon, error)
	// AnySlugTaken báo có slug nào trong texts đã được taxon khác taxonID (cả hai loại) dùng ở cùng locale.
	AnySlugTaken(ctx context.Context, taxonID string, texts []domain.Translation) (bool, error)
	// Add lưu taxon mới.
	Add(ctx context.Context, taxon *domain.Taxon) error
	// Update lưu taxon đã tải nếu version trong DB vẫn bằng taxon.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, taxon *domain.Taxon) error
	// CountActive đếm taxon đang hoạt động thuộc kind trong ids (ids không trùng).
	CountActive(ctx context.Context, kind string, ids []string) (int, error)
	// OfKind trả các id trong ids là taxon thuộc kind (kể cả đã xóa).
	OfKind(ctx context.Context, kind string, ids []string) ([]string, error)
}

// ProductRepository lưu aggregate Product; mọi method chạy trong UnitOfWork.Do.
type ProductRepository interface {
	// GetForUpdate tải và khoá sản phẩm tới hết transaction; trả domain.ErrProductNotFound nếu không có.
	GetForUpdate(ctx context.Context, id string) (*domain.Product, error)
	// AnySlugTaken báo có slug nào trong texts đã được sản phẩm khác productID dùng ở cùng locale.
	AnySlugTaken(ctx context.Context, productID string, texts []domain.ProductText) (bool, error)
	// SKUTaken báo SKU đã được biến thể khác variantID dùng (toàn hệ thống).
	SKUTaken(ctx context.Context, variantID, sku string) (bool, error)
	// Add lưu sản phẩm mới.
	Add(ctx context.Context, product *domain.Product) error
	// Update lưu sản phẩm đã tải (kể cả biến thể, lịch sử mới, hồ sơ an toàn) nếu version trong DB vẫn bằng
	// product.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, product *domain.Product) error
}

// ProductRevisionRepository lưu aggregate ProductRevision; mọi method chạy trong UnitOfWork.Do.
type ProductRevisionRepository interface {
	// GetOpenForUpdate tải và khoá bản sửa chưa applied của sản phẩm; trả domain.ErrRevisionNotFound nếu không có.
	GetOpenForUpdate(ctx context.Context, productID string) (*domain.ProductRevision, error)
	// Add lưu bản sửa mới.
	Add(ctx context.Context, revision *domain.ProductRevision) error
	// Update lưu bản sửa đã tải nếu version trong DB vẫn bằng revision.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, revision *domain.ProductRevision) error
}

// ProductEvidence đọc dữ liệu của phần upload/media mà lệnh sản phẩm/file số cần kiểm; chạy trong UnitOfWork.Do.
type ProductEvidence interface {
	// EvidenceReady báo mọi uploadIDs (không trùng) là upload tệp căn cứ (purpose evidence) đã đạt kiểm và, nếu owner khác
	// rỗng, do owner tải lên (finding 595.58: không gắn được tệp căn cứ của người khác chỉ vì biết id).
	EvidenceReady(ctx context.Context, uploadIDs []string, owner string) (bool, error)
	// HasMedia báo sản phẩm có ít nhất một ảnh công khai.
	HasMedia(ctx context.Context, productID string) (bool, error)
}

// UploadRepository lưu aggregate FileUpload; mọi method chạy trong UnitOfWork.Do.
type UploadRepository interface {
	// Get tải upload (không khoá); trả domain.ErrUploadNotFound nếu không có.
	Get(ctx context.Context, id string) (*domain.FileUpload, error)
	// GetForUpdate tải và khoá upload tới hết transaction; trả domain.ErrUploadNotFound nếu không có.
	GetForUpdate(ctx context.Context, id string) (*domain.FileUpload, error)
	// NextScanning khoá (bỏ qua dòng đang bị khoá) và trả upload đang chờ kiểm cũ nhất có id ngoài skip; nil nếu không còn.
	NextScanning(ctx context.Context, skip []string) (*domain.FileUpload, error)
	// Add lưu upload mới.
	Add(ctx context.Context, upload *domain.FileUpload) error
	// Update lưu upload đã tải nếu version trong DB vẫn bằng upload.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, upload *domain.FileUpload) error
}

// DigitalFileRepository lưu aggregate DigitalFile; mọi method chạy trong UnitOfWork.Do.
type DigitalFileRepository interface {
	// GetForUpdate tải và khoá file số tới hết transaction; trả domain.ErrDigitalFileNotFound nếu không có.
	GetForUpdate(ctx context.Context, id string) (*domain.DigitalFile, error)
	// UploadUsed báo upload đã là nội dung của một phiên bản file nào đó.
	UploadUsed(ctx context.Context, uploadID string) (bool, error)
	// ListByProduct tải mọi file số của sản phẩm (kèm hồ sơ nguồn, giấy phép) theo thứ tự tạo.
	ListByProduct(ctx context.Context, productID string) ([]*domain.DigitalFile, error)
	// Add lưu file số mới kèm phiên bản 1.
	Add(ctx context.Context, file *domain.DigitalFile) error
	// Update lưu phiên bản mới (bản cũ không sửa), hồ sơ nguồn và giấy phép nếu version trong DB vẫn bằng file.Version(), nếu
	// không trả domain.ErrVersionConflict; upload đã thuộc phiên bản khác (ghi song song) trả domain.ErrDigitalFileUploadAlreadyUsed.
	Update(ctx context.Context, file *domain.DigitalFile) error
}

// GalleryRepository lưu aggregate ProductGallery; mọi method chạy trong UnitOfWork.Do.
type GalleryRepository interface {
	// GetForUpdate tải và khoá bộ media của sản phẩm; found = false nếu sản phẩm chưa có bộ media.
	GetForUpdate(ctx context.Context, productID string) (gallery *domain.ProductGallery, found bool, err error)
	// Add lưu bộ media mới.
	Add(ctx context.Context, gallery *domain.ProductGallery) error
	// Update lưu bộ media đã tải nếu version trong DB vẫn bằng gallery.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, gallery *domain.ProductGallery) error
}

// UploadSigner ký presigned PUT để client tải thẳng lên kho object (spec §7.1); contentType nằm trong chữ ký.
type UploadSigner interface {
	// PresignPut trả URL tuyệt đối trên địa chỉ công khai của kho, hết hạn lúc expiresAt.
	PresignPut(ctx context.Context, bucket, key, contentType string, expiresAt time.Time) (string, error)
}

// QuarantineStorage là thao tác trên kho object mà bước kiểm quarantine cần; lỗi là lỗi hạ tầng (thử lại sau).
type QuarantineStorage interface {
	// Size trả dung lượng object; found = false nếu không có.
	Size(ctx context.Context, bucket, key string) (size int64, found bool, err error)
	// Open mở luồng đọc object đã có; người gọi Close.
	Open(ctx context.Context, bucket, key string) (io.ReadCloser, error)
	// Move chuyển object sang key khác trong cùng bucket (copy rồi xoá bản gốc).
	Move(ctx context.Context, bucket, fromKey, toKey string) error
	// Delete xoá object (không có thì thôi).
	Delete(ctx context.Context, bucket, key string) error
}

// MalwareScanner quét mã độc (ClamAV, bộ giả cho dev/test).
type MalwareScanner interface {
	// Scan đọc content tới hết; clean = false kèm tên chữ ký khi phát hiện. Lỗi = bộ quét không dùng được (thử lại sau).
	Scan(ctx context.Context, content io.Reader) (clean bool, signature string, err error)
}

// ProductTypeRepository lưu aggregate ProductType; mọi method chạy trong UnitOfWork.Do.
type ProductTypeRepository interface {
	// GetForUpdate tải và khoá nhóm tới hết transaction; trả domain.ErrProductTypeNotFound nếu không có.
	GetForUpdate(ctx context.Context, id string) (*domain.ProductType, error)
	// CodeTaken báo mã nhóm đã được dùng (kể cả nhóm đã xóa).
	CodeTaken(ctx context.Context, code string) (bool, error)
	// Usage trả các cặp (thuộc tính, giá trị) không trùng mà sản phẩm/biến thể đang dùng trên thuộc tính của nhóm.
	Usage(ctx context.Context, productTypeID string) ([]domain.AttributeUsage, error)
	// Add lưu nhóm mới kèm bộ thuộc tính.
	Add(ctx context.Context, productType *domain.ProductType) error
	// Update lưu nhóm đã tải (tên, bộ thuộc tính, hồ sơ an toàn) nếu version trong DB vẫn bằng productType.Version(), nếu
	// không trả domain.ErrVersionConflict.
	Update(ctx context.Context, productType *domain.ProductType) error
}
