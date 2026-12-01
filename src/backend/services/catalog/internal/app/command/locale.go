package command

import (
	"context"

	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// ApplyLocaleInput là trạng thái đầy đủ của một locale trong sự kiện localization.LocaleChanged.v1 (Fallback rỗng = vi).
type ApplyLocaleInput struct {
	Code      string
	Name      string
	Enabled   bool
	SortOrder int32
	Fallback  string
}

// Locales giữ bản sao locale của localization để dựng chuỗi fallback cho bản dịch công khai.
type Locales struct {
	unitOfWork app.UnitOfWork
	replicas   app.LocaleReplicaWriter
}

// NewLocales ghép handler từ các port (gọi ở cmd/catalog).
func NewLocales(unitOfWork app.UnitOfWork, replicas app.LocaleReplicaWriter) *Locales {
	return &Locales{unitOfWork: unitOfWork, replicas: replicas}
}

// Apply ghi đè bản sao theo Code (lệnh hệ thống của consumer, không kiểm quyền). Idempotent theo nội dung.
// Lỗi: domain.ErrValidationFailed nếu mã/tên/fallback sai dạng.
// ponytail: ghi đè theo thứ tự nhận; sự kiện không có version nên hai lần sửa cùng locale đến ngược thứ tự giữ bản cũ hơn;
// thêm version vào LocaleChanged.v2 nếu điều này xảy ra thật.
func (handler *Locales) Apply(ctx context.Context, input ApplyLocaleInput) error {
	record, err := domain.NewLocaleReplicaRecord(input.Code, input.Name, input.Enabled, input.SortOrder, input.Fallback)
	if err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error { return handler.replicas.Upsert(ctx, record) })
}
