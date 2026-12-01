// Package query chứa các truy vấn của service identity: input + DTO + handler, đọc qua port chiếu thẳng DTO (không dựng aggregate).
package query

import (
	"context"

	"github.com/google/uuid"

	"minibox/pkg/currentuser"
	"minibox/services/identity/internal/app"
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

// Preferences đọc tùy chọn hiển thị của người đang đăng nhập.
type Preferences struct {
	reader PreferencesReader
}

// NewPreferences ghép truy vấn từ port đọc (gọi ở cmd/identity).
func NewPreferences(reader PreferencesReader) *Preferences { return &Preferences{reader: reader} }

// Mine trả tùy chọn của người gọi (theo sub). Lỗi domain.ErrUnauthenticated khi ẩn danh hoặc tài khoản không còn.
func (preferences *Preferences) Mine(ctx context.Context) (PreferencesDTO, error) {
	user, ok := currentuser.From(ctx)
	if !ok {
		return PreferencesDTO{}, domain.ErrUnauthenticated
	}
	if _, err := uuid.Parse(user.ID); err != nil {
		return PreferencesDTO{}, domain.ErrUnauthenticated
	}
	dto, found, err := preferences.reader.GetPreferences(ctx, user.ID)
	if err != nil {
		return PreferencesDTO{}, err
	}
	if !found {
		return PreferencesDTO{}, domain.ErrUnauthenticated
	}
	return dto, nil
}

// Keys công bố khoá công khai và discovery cho service khác tự kiểm chữ ký access token (chỉ trong mạng nội bộ).
type Keys struct {
	keys   app.SigningKeys
	issuer string
}

// NewKeys ghép truy vấn từ key ring và issuer (URL nội bộ của identity, khớp claim iss).
func NewKeys(keys app.SigningKeys, issuer string) *Keys { return &Keys{keys: keys, issuer: issuer} }

// JWKS trả phần công khai của các khoá đang công bố.
func (keys *Keys) JWKS() []app.JSONWebKey { return keys.keys.PublishedKeys() }

// Issuer trả issuer; jwks_uri = Issuer() + "/.well-known/jwks.json".
func (keys *Keys) Issuer() string { return keys.issuer }
