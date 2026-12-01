// Package contracts là hợp đồng công khai của service identity cho service khác: sự kiện tích hợp phát qua outbox (spec §2.1),
// khớp JSON Schema trong contracts/events/ ở gốc repo. Service khác chỉ được import gói này của identity; chỉ dùng stdlib.
package contracts

// AccountRegisteredType là tên sự kiện của AccountRegisteredV1, đồng thời là tên exchange fanout trên RabbitMQ
// (contracts/events/identity.AccountRegistered.v1.json).
const AccountRegisteredType = "identity.AccountRegistered.v1"

// AccountRegisteredV1 phát khi tài khoản khách hoặc nhân viên vừa được tạo. Không mang PII (email/username): service khác cần
// thì gọi API identity. Đổi phá vỡ thì thêm V2, không sửa bản đã phát.
type AccountRegisteredV1 struct {
	// AccountID là id tài khoản (UUIDv7).
	AccountID string `json:"accountId"`
	// Kind là "customer" hoặc "staff".
	Kind string `json:"kind"`
}
