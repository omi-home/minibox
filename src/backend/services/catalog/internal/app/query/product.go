package query

import (
	"context"
	"slices"
	"time"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// Giới hạn của truy vấn công khai biến thể.
const (
	MaxPriceIDs       = 100
	MaxSupplyQuantity = 10_000
)

// Loại mã của GetVariantBarcode.
const (
	BarcodeCode128 = "code128"
	BarcodeQR      = "qr"
)

// ProductAdminDetail là chi tiết quản trị của sản phẩm: bản dịch sắp theo locale, giá trị thuộc tính theo thứ tự thuộc tính
// của nhóm (giá trị sắp theo mã), biến thể theo thứ tự tạo; Version gửi lại khi sửa.
type ProductAdminDetail struct {
	ID            string
	ProductTypeID string
	CategoryID    string
	Status        string
	Version       int64
	Translations  []domain.ProductText
	Attributes    []domain.AttributeValueInput
	TaxonIDs      []string
	Variants      []VariantRow
}

// VariantRow là biến thể trong chi tiết quản trị; Options theo thứ tự thuộc tính của nhóm; Price nil = chưa đặt giá.
type VariantRow struct {
	ID      string
	SKU     string
	Options []domain.VariantOption
	Active  bool
	Data    domain.VariantData
	Price   *int64
}

// StatusChangeRow là một dòng lịch sử trạng thái (Reason rỗng = không có).
type StatusChangeRow struct {
	FromStatus string
	ToStatus   string
	Actor      string
	Reason     string
	ChangedAt  time.Time
}

// PriceHistoryRow là một lần đặt giá.
type PriceHistoryRow struct {
	Price     int64
	ChangedBy string
	ChangedAt time.Time
}

// VariantPrice là giá hiện hành của một biến thể công khai.
type VariantPrice struct {
	VariantID string
	Price     int64
}

// VariantSupply là cách đáp ứng một số lượng của biến thể công khai và nhãn hiển thị.
type VariantSupply struct {
	SupplyMethod string
	Available    int32
	domain.SupplySplit
	Labels []string
}

// ProductSafetyAdminView là hồ sơ an toàn quản trị: cờ và cảnh báo của nhóm, thông tin sử dụng, tuyên bố theo thứ tự.
type ProductSafetyAdminView struct {
	RequiresSafetyInfo bool
	Warnings           []domain.LocalizedText
	Usage              []domain.LocalizedText
	Claims             []domain.SafetyClaim
}

// PriceDiff là giá đề xuất so với giá đang bán (Current nil = chưa có giá).
type PriceDiff struct {
	VariantID string
	SKU       string
	Current   *int64
	Proposed  int64
}

// SafetyDiff là hồ sơ an toàn đề xuất so với bản đang bán.
type SafetyDiff struct {
	CurrentUsage   []domain.LocalizedText
	ProposedUsage  []domain.LocalizedText
	CurrentClaims  []domain.SafetyClaim
	ProposedClaims []domain.SafetyClaim
}

// ProductRevisionDiff là bản sửa đang mở kèm khác biệt; Safety nil = không đổi hồ sơ an toàn. Version gửi lại khi gửi/duyệt.
type ProductRevisionDiff struct {
	ID           string
	Status       string
	CreatedBy    string
	RejectReason string
	Version      int64
	Prices       []PriceDiff
	Safety       *SafetyDiff
}

// ProductReader đọc sản phẩm cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction. found = false khi không có
// sản phẩm/biến thể theo id.
type ProductReader interface {
	// ProductDetail trả chi tiết quản trị.
	ProductDetail(ctx context.Context, id string) (detail ProductAdminDetail, found bool, err error)
	// StatusHistory trả lịch sử trạng thái theo thời gian.
	StatusHistory(ctx context.Context, productID string) (rows []StatusChangeRow, found bool, err error)
	// PriceHistory trả lịch sử giá của biến thể, mới nhất trước.
	PriceHistory(ctx context.Context, productID, variantID string) (rows []PriceHistoryRow, found bool, err error)
	// VariantCost trả cấu phần chi phí của biến thể (nil = chưa ước tính).
	VariantCost(ctx context.Context, productID, variantID string) (cost *domain.CostEstimate, found bool, err error)
	// VariantSKU trả SKU của biến thể thuộc sản phẩm.
	VariantSKU(ctx context.Context, productID, variantID string) (sku string, found bool, err error)
	// PublicPrices trả giá của các biến thể trong ids đang bán, đã có giá, thuộc sản phẩm published.
	PublicPrices(ctx context.Context, ids []string) ([]VariantPrice, error)
	// PublicSupply trả phương thức cung cấp và tồn khả dụng (0 khi chưa có tồn) của biến thể đang bán thuộc sản phẩm published.
	PublicSupply(ctx context.Context, variantID string) (method string, available int32, found bool, err error)
	// ProductSafety trả hồ sơ an toàn quản trị.
	ProductSafety(ctx context.Context, productID string) (view ProductSafetyAdminView, found bool, err error)
	// OpenRevision trả bản sửa chưa applied kèm khác biệt.
	OpenRevision(ctx context.Context, productID string) (diff ProductRevisionDiff, found bool, err error)
}

// BarcodeRenderer vẽ mã kind (BarcodeCode128, BarcodeQR) cho text ASCII in được thành SVG; tầng integrations cài.
type BarcodeRenderer interface {
	SVG(kind, text string) (string, error)
}

// Products đọc sản phẩm và biến thể.
type Products struct {
	reader  ProductReader
	barcode BarcodeRenderer
}

// NewProducts ghép handler từ port đọc và bộ vẽ mã vạch (gọi ở cmd/catalog).
func NewProducts(reader ProductReader, barcode BarcodeRenderer) *Products {
	return &Products{reader: reader, barcode: barcode}
}

// Detail trả chi tiết quản trị. Lỗi: authz.ErrForbidden (cần app.PermissionProductManage); domain.ErrProductNotFound.
func (handler *Products) Detail(ctx context.Context, id string) (ProductAdminDetail, error) {
	return read(ctx, app.PermissionProductManage, domain.ErrProductNotFound, func() (ProductAdminDetail, bool, error) { return handler.reader.ProductDetail(ctx, id) })
}

// StatusHistory trả lịch sử trạng thái. Lỗi: authz.ErrForbidden (cần app.PermissionProductManage); domain.ErrProductNotFound.
func (handler *Products) StatusHistory(ctx context.Context, productID string) ([]StatusChangeRow, error) {
	return read(ctx, app.PermissionProductManage, domain.ErrProductNotFound, func() ([]StatusChangeRow, bool, error) {
		return handler.reader.StatusHistory(ctx, productID)
	})
}

// PriceHistory trả lịch sử giá. Lỗi: authz.ErrForbidden (cần app.PermissionPriceWrite); domain.ErrVariantNotFound.
func (handler *Products) PriceHistory(ctx context.Context, productID, variantID string) ([]PriceHistoryRow, error) {
	return read(ctx, app.PermissionPriceWrite, domain.ErrVariantNotFound, func() ([]PriceHistoryRow, bool, error) {
		return handler.reader.PriceHistory(ctx, productID, variantID)
	})
}

// VariantCost trả cấu phần chi phí. Lỗi: authz.ErrForbidden (cần app.PermissionPriceWrite); domain.ErrVariantNotFound;
// domain.ErrCostNotEstimated.
func (handler *Products) VariantCost(ctx context.Context, productID, variantID string) (domain.CostEstimate, error) {
	cost, err := read(ctx, app.PermissionPriceWrite, domain.ErrVariantNotFound, func() (*domain.CostEstimate, bool, error) {
		return handler.reader.VariantCost(ctx, productID, variantID)
	})
	if err != nil {
		return domain.CostEstimate{}, err
	}
	if cost == nil {
		return domain.CostEstimate{}, domain.ErrCostNotEstimated
	}
	return *cost, nil
}

// Barcode trả SVG mã kind sinh từ SKU của biến thể. Lỗi: domain.ErrValidationFailed (kind lạ); authz.ErrForbidden (cần
// app.PermissionProductManage); domain.ErrVariantNotFound.
func (handler *Products) Barcode(ctx context.Context, productID, variantID, kind string) (string, error) {
	if kind != BarcodeCode128 && kind != BarcodeQR {
		return "", domain.ErrValidationFailed
	}
	sku, err := read(ctx, app.PermissionProductManage, domain.ErrVariantNotFound, func() (string, bool, error) {
		return handler.reader.VariantSKU(ctx, productID, variantID)
	})
	if err != nil {
		return "", err
	}
	return handler.barcode.SVG(kind, sku)
}

// Safety trả hồ sơ an toàn quản trị. Lỗi: authz.ErrForbidden (cần app.PermissionProductManage); domain.ErrProductNotFound.
func (handler *Products) Safety(ctx context.Context, productID string) (ProductSafetyAdminView, error) {
	return read(ctx, app.PermissionProductManage, domain.ErrProductNotFound, func() (ProductSafetyAdminView, bool, error) {
		return handler.reader.ProductSafety(ctx, productID)
	})
}

// Revision trả bản sửa đang mở kèm khác biệt. Lỗi: authz.ErrForbidden (cần app.PermissionProductManage); domain.ErrRevisionNotFound.
func (handler *Products) Revision(ctx context.Context, productID string) (ProductRevisionDiff, error) {
	return read(ctx, app.PermissionProductManage, domain.ErrRevisionNotFound, func() (ProductRevisionDiff, bool, error) {
		return handler.reader.OpenRevision(ctx, productID)
	})
}

// Prices trả giá hiện hành của biến thể công khai (công khai, cho order/shop); id không công khai bị bỏ.
// Lỗi: domain.ErrValidationFailed nếu ids rỗng hoặc quá MaxPriceIDs.
func (handler *Products) Prices(ctx context.Context, ids []string) ([]VariantPrice, error) {
	if len(ids) == 0 || len(ids) > MaxPriceIDs {
		return nil, domain.ErrValidationFailed
	}
	unique := slices.Clone(ids)
	slices.Sort(unique)
	return handler.reader.PublicPrices(ctx, slices.Compact(unique))
}

// Supply tách quantity (1..MaxSupplyQuantity) theo phương thức cung cấp và tồn khả dụng (công khai). Lỗi:
// domain.ErrValidationFailed; domain.ErrVariantNotFound nếu biến thể không đang bán hoặc sản phẩm chưa published.
func (handler *Products) Supply(ctx context.Context, variantID string, quantity int32) (VariantSupply, error) {
	if quantity < 1 || quantity > MaxSupplyQuantity {
		return VariantSupply{}, domain.ErrValidationFailed
	}
	method, available, found, err := handler.reader.PublicSupply(ctx, variantID)
	if err != nil {
		return VariantSupply{}, err
	}
	if !found {
		return VariantSupply{}, domain.ErrVariantNotFound
	}
	return VariantSupply{SupplyMethod: method, Available: available, SupplySplit: domain.SplitSupply(method, quantity, available),
		Labels: domain.SupplyLabels(method, available)}, nil
}

// read kiểm quyền permission rồi đọc; không thấy trả notFound.
func read[Result any](ctx context.Context, permission string, notFound error, load func() (Result, bool, error)) (Result, error) {
	var empty Result
	if err := authz.Ensure(ctx, permission, ""); err != nil {
		return empty, err
	}
	result, found, err := load()
	if err != nil {
		return empty, err
	}
	if !found {
		return empty, notFound
	}
	return result, nil
}
