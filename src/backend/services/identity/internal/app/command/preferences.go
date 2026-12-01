package command

import (
	"context"
	"time"

	"minibox/services/identity/internal/app"
)

// Preferences đổi tùy chọn hiển thị của người đang đăng nhập (tài khoản lấy từ sub, không từ body).
type Preferences struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
}

// NewPreferences ghép lệnh từ các port (gọi ở cmd/identity).
func NewPreferences(unitOfWork app.UnitOfWork, accounts app.AccountRepository) *Preferences {
	return &Preferences{unitOfWork: unitOfWork, accounts: accounts}
}

// Update đổi locale (rỗng = bỏ chọn) và múi giờ IANA, ghi audit khi có thay đổi; ghi đè theo lần gửi sau cùng (tùy chọn của chính
// mình, không cần version). Lỗi domain.ErrUnauthenticated, domain.ErrInvalidLocale, domain.ErrInvalidTimeZone.
func (preferences *Preferences) Update(ctx context.Context, locale, timeZone string) error {
	return preferences.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, preferences.accounts)
		if err != nil {
			return err
		}
		if err := account.ChangePreferences(locale, timeZone, isKnownTimeZone); err != nil {
			return err
		}
		return saveAccount(ctx, preferences.accounts, account)
	})
}

// isKnownTimeZone cho biết zone có trong cơ sở dữ liệu múi giờ IANA (cmd nhúng time/tzdata để không phụ thuộc image).
func isKnownTimeZone(zone string) bool {
	_, err := time.LoadLocation(zone)
	return err == nil
}
