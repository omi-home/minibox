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
