package command

import (
	"context"
	"strings"

	"minibox/pkg/apperr"
	"minibox/pkg/audit"
	"minibox/pkg/authz"
	"minibox/templates/service/internal/app"
	"minibox/templates/service/internal/domain"
)

// ErrVersionInvalid là lỗi khi client không gửi version (phải ≥ 1, lấy từ lần đọc trước).
var ErrVersionInvalid = apperr.New(apperr.Validation, "sample.version_invalid", "Thiếu phiên bản của sample.")

// RenameSampleInput là dữ liệu đổi tên; Version là phiên bản client đã đọc (optimistic concurrency).
type RenameSampleInput struct {
	ID      string
	Name    string
	Version int32
}

// Validate kiểm hình thức input: tên không rỗng, version ≥ 1. Trả domain.ErrNameInvalid hoặc ErrVersionInvalid.
func (input RenameSampleInput) Validate() error {
	if strings.TrimSpace(input.Name) == "" {
		return domain.ErrNameInvalid
	}
	if input.Version < 1 {
		return ErrVersionInvalid
	}
	return nil
}

// RenameSample đổi tên sample đã có.
type RenameSample struct {
	unitOfWork app.UnitOfWork
	samples    app.SampleRepository
}

// NewRenameSample ghép handler từ các port (gọi ở cmd/<svc>).
func NewRenameSample(unitOfWork app.UnitOfWork, samples app.SampleRepository) *RenameSample {
	return &RenameSample{unitOfWork: unitOfWork, samples: samples}
}

// Handle đổi tên trong một transaction: khoá bản ghi, kiểm quyền theo phạm vi của bản ghi, kiểm version, lưu + audit.
// Lỗi: domain.ErrSampleNotFound, domain.ErrVersionConflict, domain.ErrNameInvalid, authz.ErrForbidden.
func (handler *RenameSample) Handle(ctx context.Context, input RenameSampleInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		sample, err := handler.samples.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		// Phạm vi lấy từ bản ghi đã tải, không từ input (vd. kho của bản ghi); sample không có phạm vi nên chỉ "*".
		if err := authz.Ensure(ctx, app.PermissionWrite, ""); err != nil {
			return err
		}
		if sample.Version() != input.Version {
			return domain.ErrVersionConflict
		}
		if err := sample.Rename(input.Name); err != nil {
			return err
		}
		if err := handler.samples.Update(ctx, sample); err != nil {
			return err
		}
		return audit.Write(ctx, audit.Entry{Action: "SampleRenamed", AggregateType: "Sample", AggregateID: sample.ID(),
			Payload: map[string]string{"name": sample.Name()}})
	})
}
