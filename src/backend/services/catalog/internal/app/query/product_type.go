package query

import (
	"cmp"
	"context"
	"slices"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// ProductTypeAdminRow là nhóm sản phẩm kèm tên, bộ thuộc tính (theo thứ tự, giá trị cho phép theo thứ tự, nhãn sắp theo
// locale) và hồ sơ an toàn cho trang quản trị; Version gửi lại khi sửa/xóa.
type ProductTypeAdminRow struct {
	ID                 string
	Code               string
	SortOrder          int32
	Archived           bool
	Version            int64
	Names              []domain.Label
	Attributes         []domain.Attribute
	RequiresSafetyInfo bool
	Warnings           []domain.LocalizedText
}

// ProductTypeReader đọc nhóm sản phẩm cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type ProductTypeReader interface {
	// ListAllProductTypes trả mọi nhóm (kể cả đã xóa).
	ListAllProductTypes(ctx context.Context) ([]ProductTypeAdminRow, error)
}

// ProductTypes đọc nhóm sản phẩm.
type ProductTypes struct {
	reader ProductTypeReader
}

// NewProductTypes ghép handler từ port đọc (gọi ở cmd/catalog).
func NewProductTypes(reader ProductTypeReader) *ProductTypes {
	return &ProductTypes{reader: reader}
}

// Admin trả mọi nhóm sắp theo thứ tự rồi mã. Lỗi: authz.ErrForbidden nếu thiếu app.PermissionAttributeManage.
func (handler *ProductTypes) Admin(ctx context.Context) ([]ProductTypeAdminRow, error) {
	if err := authz.Ensure(ctx, app.PermissionAttributeManage, ""); err != nil {
		return nil, err
	}
	rows, err := handler.reader.ListAllProductTypes(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(left, right ProductTypeAdminRow) int {
		return cmp.Or(cmp.Compare(left.SortOrder, right.SortOrder), cmp.Compare(left.Code, right.Code))
	})
	return rows, nil
}
