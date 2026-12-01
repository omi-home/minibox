// Package app là tầng ứng dụng của service catalog: command/ (đổi trạng thái qua aggregate + UnitOfWork) và query/ (đọc
// chiếu thẳng DTO). Gói này khai port do app cần; tầng store cài đặt. Không pgx/HTTP/JWT trong chữ ký (spec §5.1).
package app

import (
	"context"
	"time"

	"minibox/services/catalog/internal/domain"
)

// Quyền của service catalog (seed ở database/schemas/identity: catalog.product.manage từ migration 0007, còn lại 0014);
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
)

// Clock trả thời điểm hiện tại; cmd truyền time.Now, test truyền đồng hồ giả.
type Clock func() time.Time

// UnitOfWork chạy work trong một transaction (uow.UnitOfWork thoả); repository và audit trong work dùng chung transaction
// qua ctx, commit một lần khi work trả nil.
type UnitOfWork interface {
	Do(ctx context.Context, work func(ctx context.Context) error) error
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

// ProductEvidence đọc dữ liệu của phần upload/media/file số mà lệnh sản phẩm cần kiểm; chạy trong UnitOfWork.Do.
type ProductEvidence interface {
	// EvidenceReady báo mọi uploadIDs là upload tệp căn cứ (purpose evidence) đã đạt kiểm.
	EvidenceReady(ctx context.Context, uploadIDs []string) (bool, error)
	// HasMedia báo sản phẩm có ít nhất một ảnh công khai.
	HasMedia(ctx context.Context, productID string) (bool, error)
	// FileRightsBlockers trả id file số của sản phẩm còn thiếu hồ sơ quyền để bán tính tới ngày today (chặn xuất bản).
	FileRightsBlockers(ctx context.Context, productID string, today time.Time) ([]string, error)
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
