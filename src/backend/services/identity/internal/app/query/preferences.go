// Package query chứa các truy vấn của service identity: input + DTO + handler, đọc qua port chiếu thẳng DTO (không dựng aggregate).
package query

import (
	"context"

	"github.com/google/uuid"

	"minibox/pkg/currentuser"
	"minibox/services/identity/internal/domain"
)

// PreferencesDTO là tùy chọn hiển thị của tài khoản; Locale rỗng = chưa chọn (BFF theo cookie/Accept-Language).
type PreferencesDTO struct {
	Locale, TimeZone string
}

// PreferencesReader đọc tùy chọn cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type PreferencesReader interface {
	// GetPreferences trả found = false nếu tài khoản không tồn tại.
	GetPreferences(ctx context.Context, accountID string) (preferences PreferencesDTO, found bool, err error)
}

// GetMyPreferences đọc tùy chọn hiển thị của người đang đăng nhập.
type GetMyPreferences struct {
	reader PreferencesReader
}

// NewGetMyPreferences ghép handler từ port đọc (gọi ở cmd/identity).
func NewGetMyPreferences(reader PreferencesReader) *GetMyPreferences {
	return &GetMyPreferences{reader: reader}
}

// Handle trả tùy chọn của người gọi (theo sub). Lỗi domain.ErrUnauthenticated khi ẩn danh hoặc tài khoản không còn.
func (handler *GetMyPreferences) Handle(ctx context.Context) (PreferencesDTO, error) {
	user, ok := currentuser.From(ctx)
	if !ok {
		return PreferencesDTO{}, domain.ErrUnauthenticated
	}
	if _, err := uuid.Parse(user.ID); err != nil {
		return PreferencesDTO{}, domain.ErrUnauthenticated
	}
	dto, found, err := handler.reader.GetPreferences(ctx, user.ID)
	if err != nil {
		return PreferencesDTO{}, err
	}
	if !found {
		return PreferencesDTO{}, domain.ErrUnauthenticated
	}
	return dto, nil
}
