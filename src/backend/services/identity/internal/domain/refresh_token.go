package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"time"
)

// Thời hạn phiên và token (spec §3.2).
const (
	// RefreshTokenMaxLength là độ dài tối đa của token client gửi (token thật 43 ký tự); dài hơn bị từ chối không băm (173.53).
	RefreshTokenMaxLength = 64
	// AccessTokenLifetime là thời hạn access token.
	AccessTokenLifetime = 5 * time.Minute
)

// SessionIdleTimeout trả thời gian không dùng refresh token thì phiên hết hạn: 30 phút cho nhân viên, 30 ngày cho khách.
func SessionIdleTimeout(kind Kind) time.Duration {
	if kind == KindStaff {
		return 30 * time.Minute
	}
	return 30 * 24 * time.Hour
}

// SessionMaxLifetime trả thời gian tối đa của phiên kể từ đăng nhập: 8 giờ cho nhân viên; false = không giới hạn (khách).
func SessionMaxLifetime(kind Kind) (time.Duration, bool) {
	if kind == KindStaff {
		return 8 * time.Hour, true
	}
	return 0, false
}

// RefreshToken là một refresh token của phiên; khoá là SHA-256 của token ngẫu nhiên 256 bit (server không giữ token thô).
// Các token cùng familyID là một phiên: mỗi lần làm mới xoay sang token mới, token cũ thành đã dùng. Token đã dùng bị đưa lại
// là dấu hiệu bị đánh cắp: thu hồi cả phiên (repository), không có thời gian ân hạn.
type RefreshToken struct {
	hash            []byte
	familyID        string
	accountID       string
	authTime        time.Time
	authMethods     []string
	issuedAt        time.Time
	expiresAt       time.Time
	familyExpiresAt time.Time // zero = không giới hạn tuyệt đối
	usedAt          time.Time
	revokedAt       time.Time
}

// RefreshTokenState là dữ liệu lưu của RefreshToken (zero time = NULL), dùng để dựng lại và ghi.
type RefreshTokenState struct {
	Hash            []byte
	FamilyID        string
	AccountID       string
	AuthTime        time.Time
	AuthMethods     []string
	IssuedAt        time.Time
	ExpiresAt       time.Time
	FamilyExpiresAt time.Time
	UsedAt          time.Time
	RevokedAt       time.Time
}

// RestoreRefreshToken dựng lại token đã lưu; chỉ repository dùng.
func RestoreRefreshToken(state RefreshTokenState) *RefreshToken {
	return &RefreshToken{hash: state.Hash, familyID: state.FamilyID, accountID: state.AccountID, authTime: state.AuthTime,
		authMethods: slices.Clone(state.AuthMethods), issuedAt: state.IssuedAt, expiresAt: state.ExpiresAt,
		familyExpiresAt: state.FamilyExpiresAt, usedAt: state.UsedAt, revokedAt: state.RevokedAt}
}

// State trả dữ liệu để lưu.
func (token *RefreshToken) State() RefreshTokenState {
	return RefreshTokenState{Hash: token.hash, FamilyID: token.familyID, AccountID: token.accountID, AuthTime: token.authTime,
		AuthMethods: slices.Clone(token.authMethods), IssuedAt: token.issuedAt, ExpiresAt: token.expiresAt,
		FamilyExpiresAt: token.familyExpiresAt, UsedAt: token.usedAt, RevokedAt: token.revokedAt}
}

// OpenSession mở phiên mới familyID (UUIDv7 do app sinh) cho tài khoản accountID loại kind đã xác thực bằng authMethods lúc
// now. Trả token đầu tiên của phiên và giá trị thô trả cho BFF (chỉ lộ một lần).
func OpenSession(familyID, accountID string, kind Kind, authMethods []string, now time.Time) (*RefreshToken, string) {
	var familyExpiresAt time.Time
	if maxLifetime, limited := SessionMaxLifetime(kind); limited {
		familyExpiresAt = now.Add(maxLifetime)
	}
	return newRefreshToken(familyID, accountID, kind, now, slices.Clone(authMethods), familyExpiresAt, now)
}

// Rotate đổi token này lấy token mới cùng phiên với loại tài khoản kind hiện tại; token này thành đã dùng.
// Thứ tự kiểm: đã thu hồi → ErrInvalidRefreshToken; đã dùng → ErrRefreshTokenReused (kể cả đã hết hạn, finding 173.54);
// hết hạn → ErrInvalidRefreshToken.
func (token *RefreshToken) Rotate(kind Kind, now time.Time) (*RefreshToken, string, error) {
	if !token.revokedAt.IsZero() {
		return nil, "", ErrInvalidRefreshToken
	}
	if !token.usedAt.IsZero() {
		return nil, "", ErrRefreshTokenReused
	}
	if !token.expiresAt.After(now) {
		return nil, "", ErrInvalidRefreshToken
	}
	token.usedAt = now
	next, value := newRefreshToken(token.familyID, token.accountID, kind, token.authTime, token.authMethods, token.familyExpiresAt, now)
	return next, value, nil
}

func newRefreshToken(familyID, accountID string, kind Kind, authTime time.Time, authMethods []string, familyExpiresAt, now time.Time) (*RefreshToken, string) {
	value := base64.RawURLEncoding.EncodeToString(randomBytes(32))
	expiresAt := now.Add(SessionIdleTimeout(kind))
	if !familyExpiresAt.IsZero() && familyExpiresAt.Before(expiresAt) {
		expiresAt = familyExpiresAt
	}
	return &RefreshToken{hash: HashRefreshToken(value), familyID: familyID, accountID: accountID, authTime: authTime,
		authMethods: slices.Clone(authMethods), issuedAt: now, expiresAt: expiresAt, familyExpiresAt: familyExpiresAt}, value
}

// HashRefreshToken tính khoá lưu trữ (SHA-256 của UTF-8) của token client gửi.
func HashRefreshToken(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

// ValidRefreshTokenInput cho biết token client gửi có độ dài 1..RefreshTokenMaxLength (ngoài khoảng thì không băm, không tra DB).
func ValidRefreshTokenInput(token string) bool {
	return token != "" && len(token) <= RefreshTokenMaxLength
}

// FamilyID trả phiên chứa token.
func (token *RefreshToken) FamilyID() string { return token.familyID }

// AccountID trả tài khoản của phiên.
func (token *RefreshToken) AccountID() string { return token.accountID }

// AuthTime trả thời điểm xác thực gốc của phiên (giữ qua các lần xoay).
func (token *RefreshToken) AuthTime() time.Time { return token.authTime }

// AuthMethods trả phương thức xác thực gốc của phiên ("pwd", "mfa", "google"…).
func (token *RefreshToken) AuthMethods() []string { return slices.Clone(token.authMethods) }

// ExpiresAt trả hạn của token: min(lúc cấp + thời gian không hoạt động, hạn tối đa của phiên).
func (token *RefreshToken) ExpiresAt() time.Time { return token.expiresAt }

// Revoked cho biết token đã bị thu hồi.
func (token *RefreshToken) Revoked() bool { return !token.revokedAt.IsZero() }
