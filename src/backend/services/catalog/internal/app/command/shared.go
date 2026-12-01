// Package command chứa các lệnh đổi trạng thái của service catalog: input + Validate() + handler.
// Handler: Validate → authz.Ensure (quyền catalog không có phạm vi dữ liệu nên kiểm trước khi khoá/tải) → UnitOfWork.Do(tải/tạo
// aggregate → method domain → lưu + audit từng event).
package command

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"minibox/pkg/audit"
	"minibox/services/catalog/internal/domain"
)

// MaxTranslations là số bản dịch/nhãn tối đa mỗi danh sách trong một lệnh (chặn payload phình; chi tiết do aggregate kiểm).
const MaxTranslations = 50

// newID sinh UUIDv7 cho bản ghi mới. ponytail: uuid.NewV7 chỉ lỗi khi nguồn ngẫu nhiên của hệ điều hành hỏng; khi đó dừng hẳn.
func newID() string {
	id, err := uuid.NewV7()
	if err != nil {
		panic(fmt.Errorf("command: sinh UUIDv7: %w", err))
	}
	return id.String()
}

// writeEvents ghi mỗi event của aggregate một dòng audit_log trong transaction đang mở ở ctx.
func writeEvents(ctx context.Context, events []domain.Event) error {
	for _, event := range events {
		if err := audit.Write(ctx, audit.Entry{Action: event.Action, AggregateType: event.AggregateType, AggregateID: event.AggregateID,
			Payload: event.Payload}); err != nil {
			return err
		}
	}
	return nil
}

// validateTranslationCount kiểm có 1..MaxTranslations bản dịch; sai trả domain.ErrValidationFailed.
func validateTranslationCount(count int) error {
	if count == 0 || count > MaxTranslations {
		return domain.ErrValidationFailed
	}
	return nil
}
