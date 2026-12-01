package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"minibox/pkg/inbox"
	"minibox/services/catalog/internal/app/command"
	"minibox/services/catalog/internal/domain"
	localization "minibox/services/localization/contracts"
)

// LocaleApplier ghi đè bản sao một locale; command.Locales thoả.
type LocaleApplier interface {
	Apply(ctx context.Context, input command.ApplyLocaleInput) error
}

// LocaleChanged trả handler inbox cho localization.LocaleChanged.v1: ghi đè bản sao locale trong transaction của inbox.
// Sự kiện không giải được hoặc sai dạng (mã/tên/fallback) bị bỏ kèm cảnh báo thay vì thử lại tới dead-letter, vì gửi lại
// cũng không hợp lệ; lỗi khác trả về để inbox thử lại.
func LocaleChanged(locales LocaleApplier) inbox.Handler {
	return func(ctx context.Context, delivery inbox.Delivery) error {
		var event localization.LocaleChangedV1
		if err := json.Unmarshal(delivery.Body, &event); err != nil {
			slog.WarnContext(ctx, "bỏ sự kiện locale không giải được", "message_id", delivery.MessageID, "error", err)
			return nil
		}
		fallback := ""
		if event.FallbackCode != nil {
			fallback = *event.FallbackCode
		}
		err := locales.Apply(ctx, command.ApplyLocaleInput{Code: event.Code, Name: event.Name, Enabled: event.Enabled, SortOrder: event.SortOrder,
			Fallback: fallback})
		if errors.Is(err, domain.ErrValidationFailed) {
			slog.WarnContext(ctx, "bỏ sự kiện locale sai dạng", "message_id", delivery.MessageID, "code", event.Code)
			return nil
		}
		return err
	}
}
