// Package contracts là hợp đồng công khai của service localization cho service khác: sự kiện tích hợp phát qua outbox
// (spec §2.1), khớp JSON Schema trong contracts/events/ ở gốc repo. Service khác chỉ được import gói này của localization;
// chỉ dùng stdlib.
package contracts

// LocaleChangedType là tên sự kiện của LocaleChangedV1, đồng thời là tên exchange fanout trên RabbitMQ
// (contracts/events/localization.LocaleChanged.v1.json).
const LocaleChangedType = "localization.LocaleChanged.v1"

// LocaleChangedV1 phát khi locale được tạo hoặc sửa. Mang trạng thái đầy đủ để service có bảng *_translation giữ bản sao
// danh sách locale (ghi đè theo Code). Đổi phá vỡ thì thêm V2, không sửa bản đã phát.
type LocaleChangedV1 struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	SortOrder int32  `json:"sortOrder"`
	// FallbackCode là locale rơi về; nil = rơi thẳng về vi.
	FallbackCode *string `json:"fallbackCode"`
}

// MessagesPublishedType là tên sự kiện của MessagesPublishedV1, đồng thời là tên exchange fanout mà BFF shop/admin bind queue
// tạm vào (contracts/events/localization.MessagesPublished.v1.json).
const MessagesPublishedType = "localization.MessagesPublished.v1"

// MessagesPublishedV1 phát khi chuỗi giao diện của (Locale, Namespace) vừa được xuất bản; BFF làm mới cache namespace đó.
// Không mang nội dung chuỗi: BFF nạp lại qua GET /messages/{locale}/{namespace}.
type MessagesPublishedV1 struct {
	Locale    string `json:"locale"`
	Namespace string `json:"namespace"`
	// Keys là các key vừa xuất bản, ít nhất một.
	Keys []string `json:"keys"`
}
