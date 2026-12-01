package domain

// Nhãn nguồn cung hiển thị ở shop (BRD BR-CAT-03).
const (
	LabelInStock     = "in_stock"
	LabelMadeToOrder = "made_to_order"
	LabelOutOfStock  = "out_of_stock"
)

// SupplySplit là cách đáp ứng một số lượng: lấy từ tồn, in theo đơn, không đáp ứng được.
type SupplySplit struct {
	FromStock   int32
	ToMake      int32
	Unavailable int32
}

// SplitSupply tách quantity (> 0, app kiểm) theo phương thức cung cấp method và tồn khả dụng available (âm coi như 0):
// stock_only lấy tồn, phần thiếu không đáp ứng; made_to_order in hết; stock_then_make lấy tồn trước, phần thiếu in.
// Phương thức lạ coi như không đáp ứng được.
func SplitSupply(method string, quantity, available int32) SupplySplit {
	fromStock := min(quantity, max(available, 0))
	switch method {
	case SupplyStockOnly:
		return SupplySplit{FromStock: fromStock, Unavailable: quantity - fromStock}
	case SupplyMadeToOrder:
		return SupplySplit{ToMake: quantity}
	case SupplyStockThenMake:
		return SupplySplit{FromStock: fromStock, ToMake: quantity - fromStock}
	default:
		return SupplySplit{Unavailable: quantity}
	}
}

// SupplyLabels trả nhãn hiển thị theo phương thức method và tồn khả dụng available.
func SupplyLabels(method string, available int32) []string {
	switch method {
	case SupplyStockOnly:
		if available > 0 {
			return []string{LabelInStock}
		}
		return []string{LabelOutOfStock}
	case SupplyMadeToOrder:
		return []string{LabelMadeToOrder}
	case SupplyStockThenMake:
		if available > 0 {
			return []string{LabelInStock, LabelMadeToOrder}
		}
		return []string{LabelMadeToOrder}
	default:
		return []string{LabelOutOfStock}
	}
}
