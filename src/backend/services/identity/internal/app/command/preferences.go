package command

import (
	"context"
	"time"

	"minibox/services/identity/internal/app"
)

// UpdatePreferencesInput là locale BCP 47 (rỗng = bỏ chọn) và múi giờ IANA mới.
type UpdatePreferencesInput struct {
	Locale, TimeZone string
}

// UpdatePreferences đổi tùy chọn hiển thị của người đang đăng nhập (tài khoản lấy từ sub, không từ body).
type UpdatePreferences struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
}

// NewUpdatePreferences ghép handler từ các port (gọi ở cmd/identity).
func NewUpdatePreferences(unitOfWork app.UnitOfWork, accounts app.AccountRepository) *UpdatePreferences {
	return &UpdatePreferences{unitOfWork: unitOfWork, accounts: accounts}
}

// Handle đổi tùy chọn, ghi audit khi có thay đổi; ghi đè theo lần gửi sau cùng (tùy chọn của chính mình, không cần version).
// Lỗi domain.ErrUnauthenticated, domain.ErrInvalidLocale, domain.ErrInvalidTimeZone.
func (handler *UpdatePreferences) Handle(ctx context.Context, input UpdatePreferencesInput) error {
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, handler.accounts)
		if err != nil {
			return err
		}
		if err := account.ChangePreferences(input.Locale, input.TimeZone, isKnownTimeZone); err != nil {
			return err
		}
		return saveAccount(ctx, handler.accounts, account)
	})
}

// isKnownTimeZone cho biết zone có trong cơ sở dữ liệu múi giờ IANA (cmd nhúng time/tzdata để không phụ thuộc image).
func isKnownTimeZone(zone string) bool {
	_, err := time.LoadLocation(zone)
	return err == nil
}
