// Package app là tầng ứng dụng của service sample: command/ (đổi trạng thái qua aggregate + UnitOfWork) và query/ (đọc
// chiếu thẳng DTO). Gói này khai port do app cần; tầng store cài đặt. Không pgx/HTTP/JWT trong chữ ký (spec §5.1).
package app

import (
	"context"

	"minibox/templates/service/internal/domain"
)

// Quyền của service sample, cấp qua identity; kiểm trên route bằng authz.Permission và trong handler bằng authz.Ensure.
const (
	PermissionRead  = "sample.read"
	PermissionWrite = "sample.write"
)

// UnitOfWork chạy work trong một transaction (uow.UnitOfWork thoả); repository, outbox và audit trong work dùng chung
// transaction qua ctx, commit một lần khi work trả nil.
type UnitOfWork interface {
	Do(ctx context.Context, work func(ctx context.Context) error) error
}

// SampleRepository lưu aggregate Sample; mọi method chạy trong UnitOfWork.Do.
type SampleRepository interface {
	// GetForUpdate tải và khoá sample tới hết transaction; trả domain.ErrSampleNotFound nếu không có.
	GetForUpdate(ctx context.Context, id string) (*domain.Sample, error)
	// Add lưu sample mới.
	Add(ctx context.Context, sample *domain.Sample) error
	// Update lưu sample đã tải nếu version trong DB vẫn bằng sample.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, sample *domain.Sample) error
}

// EventPublisher ghi sự kiện tích hợp (struct trong contracts) để gửi sau khi transaction commit (outbox).
type EventPublisher interface {
	Publish(ctx context.Context, messageType string, event any) error
}
