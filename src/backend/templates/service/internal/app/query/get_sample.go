// Package query chứa các truy vấn của service sample: input + DTO + handler, đọc qua port chiếu thẳng DTO (không dựng aggregate).
package query

import (
	"context"

	"minibox/pkg/authz"
	"minibox/templates/service/internal/app"
)

// SampleDTO là sample trả cho client.
type SampleDTO struct {
	ID      string
	Name    string
	Version int32
}

// SampleReader đọc sample cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type SampleReader interface {
	// GetSample trả domain.ErrSampleNotFound nếu không có.
	GetSample(ctx context.Context, id string) (SampleDTO, error)
}

// GetSampleInput là định danh sample cần đọc.
type GetSampleInput struct {
	ID string
}

// GetSample đọc một sample.
type GetSample struct {
	reader SampleReader
}

// NewGetSample ghép handler từ port đọc (gọi ở cmd/<svc>).
func NewGetSample(reader SampleReader) *GetSample {
	return &GetSample{reader: reader}
}

// Handle trả sample theo id. Lỗi: domain.ErrSampleNotFound; authz.ErrForbidden nếu thiếu app.PermissionRead.
func (handler *GetSample) Handle(ctx context.Context, input GetSampleInput) (SampleDTO, error) {
	sample, err := handler.reader.GetSample(ctx, input.ID)
	if err != nil {
		return SampleDTO{}, err
	}
	if err := authz.Ensure(ctx, app.PermissionRead, ""); err != nil {
		return SampleDTO{}, err
	}
	return sample, nil
}
