// Package contracts là hợp đồng công khai của service catalog cho service khác: sự kiện tích hợp phát qua outbox (spec §2.1),
// khớp JSON Schema trong contracts/events/ ở gốc repo. Service khác chỉ được import gói này của catalog; chỉ dùng stdlib.
package contracts

// VariantChangedType là tên sự kiện của VariantChangedV1, đồng thời là tên exchange fanout trên RabbitMQ
// (contracts/events/catalog.VariantChanged.v1.json); service cần bản sao biến thể bind một queue bền vào đây.
const VariantChangedType = "catalog.VariantChanged.v1"

// VariantChangedV1 phát khi biến thể được tạo, sửa dữ liệu riêng hoặc vô hiệu/kích hoạt lại. Mang trạng thái đầy đủ để kho,
// giỏ, đơn, vận chuyển ghi đè bản sao theo VariantID; nhãn tổ hợp và ảnh đọc qua API catalog. Đổi phá vỡ thì thêm V2.
type VariantChangedV1 struct {
	VariantID string `json:"variantId"`
	ProductID string `json:"productId"`
	// SKU duy nhất toàn hệ thống, chữ hoa, không đổi sau khi tạo.
	SKU string `json:"sku"`
	// TrackingMode là sku, lot hoặc serial.
	TrackingMode string `json:"trackingMode"`
	// Active = false là đã vô hiệu: không thêm vào giỏ, không hiện để chọn trên shop.
	Active bool `json:"active"`
	// Kích thước/khối lượng nil = chưa có.
	WeightGrams *int32 `json:"weightGrams"`
	LengthMm    *int32 `json:"lengthMm"`
	WidthMm     *int32 `json:"widthMm"`
	HeightMm    *int32 `json:"heightMm"`
}
