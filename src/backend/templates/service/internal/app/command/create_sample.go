// Package command chứa các lệnh đổi trạng thái của service sample: mỗi file một lệnh gồm input + Validate() + handler.
// Handler: Validate → authz.Ensure → UnitOfWork.Do(tải/tạo aggregate → method domain → lưu + outbox + audit).
package command

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"minibox/pkg/audit"
	"minibox/pkg/authz"
	"minibox/templates/service/contracts"
	"minibox/templates/service/internal/app"
	"minibox/templates/service/internal/domain"
)

// CreateSampleInput là dữ liệu tạo sample.
type CreateSampleInput struct {
	Name string
}

// Validate kiểm hình thức input trước khi chạm DB: tên không rỗng (độ dài do domain kiểm). Trả domain.ErrNameInvalid.
func (input CreateSampleInput) Validate() error {
	if strings.TrimSpace(input.Name) == "" {
		return domain.ErrNameInvalid
	}
	return nil
}

// CreateSampleOutput là kết quả tạo sample.
type CreateSampleOutput struct {
	ID string
}

// CreateSample tạo sample mới, phát contracts.SampleCreatedV1 và ghi audit trong cùng transaction.
type CreateSample struct {
	unitOfWork app.UnitOfWork
	samples    app.SampleRepository
	events     app.EventPublisher
}

// NewCreateSample ghép handler từ các port (gọi ở cmd/<svc>).
func NewCreateSample(unitOfWork app.UnitOfWork, samples app.SampleRepository, events app.EventPublisher) *CreateSample {
	return &CreateSample{unitOfWork: unitOfWork, samples: samples, events: events}
}

// Handle tạo sample. Lỗi: domain.ErrNameInvalid; authz.ErrUnauthenticated/ErrForbidden nếu thiếu quyền app.PermissionWrite
// ở phạm vi "*". Không idempotent tự thân: route bọc middleware Idempotency-Key.
func (handler *CreateSample) Handle(ctx context.Context, input CreateSampleInput) (CreateSampleOutput, error) {
	if err := input.Validate(); err != nil {
		return CreateSampleOutput{}, err
	}
	// Sample mới chưa có phạm vi dữ liệu nên chỉ quyền toàn cục được tạo.
	if err := authz.Ensure(ctx, app.PermissionWrite, ""); err != nil {
		return CreateSampleOutput{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return CreateSampleOutput{}, fmt.Errorf("sample: sinh id: %w", err)
	}
	sample, err := domain.NewSample(id.String(), input.Name)
	if err != nil {
		return CreateSampleOutput{}, err
	}
	err = handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := handler.samples.Add(ctx, sample); err != nil {
			return err
		}
		event := contracts.SampleCreatedV1{SampleID: sample.ID(), Name: sample.Name()}
		if err := handler.events.Publish(ctx, contracts.SampleCreatedType, event); err != nil {
			return err
		}
		return audit.Write(ctx, audit.Entry{Action: "SampleCreated", AggregateType: "Sample", AggregateID: sample.ID(), Payload: event})
	})
	if err != nil {
		return CreateSampleOutput{}, err
	}
	return CreateSampleOutput{ID: sample.ID()}, nil
}
