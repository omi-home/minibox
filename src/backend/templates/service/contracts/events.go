// Package contracts là hợp đồng công khai của service sample cho service khác: sự kiện tích hợp phát qua outbox (spec §2.1).
// Service khác chỉ được import gói này của sample; chỉ dùng stdlib.
package contracts

// SampleCreatedType là tên sự kiện có phiên bản của SampleCreatedV1, đồng thời là tên exchange fanout trên RabbitMQ.
const SampleCreatedType = "sample.SampleCreated.v1"

// SampleCreatedV1 phát khi tạo sample mới. Đổi phá vỡ thì thêm SampleCreatedV2, không sửa bản đã phát.
type SampleCreatedV1 struct {
	SampleID string `json:"sampleId"`
	Name     string `json:"name"`
}
