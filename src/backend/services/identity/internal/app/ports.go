// Package app là tầng ứng dụng của service identity: command/ (đổi trạng thái qua aggregate + UnitOfWork) và query/ (đọc
// chiếu thẳng DTO). Gói này khai port do app cần; tầng store và integrations cài đặt. Không pgx/HTTP/JWT trong chữ ký (spec §5.1).
package app

import (
	"context"
	"time"

	"minibox/services/identity/internal/domain"
)

// Clock trả thời điểm hiện tại (UTC); cmd truyền time.Now, test truyền đồng hồ giả để kiểm hạn phiên/mã.
type Clock func() time.Time

// UnitOfWork chạy work trong một transaction (uow.UnitOfWork thoả); repository, outbox và audit trong work dùng chung
// transaction qua ctx, commit một lần khi work trả nil.
type UnitOfWork interface {
	Do(ctx context.Context, work func(ctx context.Context) error) error
}

// AccountRepository lưu aggregate Account (kèm MFA, mã khôi phục, mã xác minh, link đặt lại, liên kết xã hội, phân công);
// mọi method chạy trong UnitOfWork.Do.
type AccountRepository interface {
	// GetForUpdate tải và khoá tài khoản tới hết transaction; found = false nếu không có.
	GetForUpdate(ctx context.Context, id string) (account *domain.Account, found bool, err error)
	// FindIDByLogin tìm id tài khoản có email hoặc username bằng login đã chuẩn hoá.
	FindIDByLogin(ctx context.Context, login string) (id string, found bool, err error)
	// FindIDByExternalLogin tìm id tài khoản đã liên kết danh tính (provider, subject).
	FindIDByExternalLogin(ctx context.Context, provider, subject string) (id string, found bool, err error)
	// FindIDByEmailVerificationToken tìm id tài khoản có link xác minh email đang chờ khớp bản băm token.
	FindIDByEmailVerificationToken(ctx context.Context, tokenHash []byte) (id string, found bool, err error)
	// FindIDByPasswordResetToken tìm id tài khoản có link đặt lại mật khẩu đang chờ khớp bản băm token.
	FindIDByPasswordResetToken(ctx context.Context, tokenHash []byte) (id string, found bool, err error)
	// FindIDByExternalLinkToken tìm id tài khoản có yêu cầu liên kết danh tính đang chờ khớp bản băm link token.
	FindIDByExternalLinkToken(ctx context.Context, tokenHash []byte) (id string, found bool, err error)
	// Add lưu tài khoản mới.
	Add(ctx context.Context, account *domain.Account) error
	// Update lưu tài khoản đã tải nếu version trong DB vẫn bằng account.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, account *domain.Account) error
	// LockGlobalOwners khoá tuần tự mọi thay đổi phân công owner phạm vi "*" tới hết transaction rồi đếm số phân công đó.
	LockGlobalOwners(ctx context.Context) (count int, err error)
}

// LoginThrottleRepository lưu bộ đếm nhập sai; mọi method chạy trong UnitOfWork.Do.
type LoginThrottleRepository interface {
	// Lock khoá tuần tự theo key tới hết transaction (kể cả khi chưa có dòng) rồi nạp bộ đếm (rỗng nếu chưa từng sai).
	// Gọi theo cùng thứ tự khoá ở mọi lệnh (định danh trước, IP sau) để không deadlock.
	Lock(ctx context.Context, key string) (*domain.LoginThrottle, error)
	// Save ghi bộ đếm (thêm hoặc cập nhật).
	Save(ctx context.Context, throttle *domain.LoginThrottle) error
}

// RefreshTokenRepository lưu refresh token; mọi method chạy trong UnitOfWork.Do.
type RefreshTokenRepository interface {
	// GetForUpdate tải và khoá token theo bản băm; found = false nếu không có.
	GetForUpdate(ctx context.Context, hash []byte) (token *domain.RefreshToken, found bool, err error)
	// Add lưu token mới.
	Add(ctx context.Context, token *domain.RefreshToken) error
	// MarkUsed lưu thời điểm token đã xoay (sau domain.RefreshToken.Rotate).
	MarkUsed(ctx context.Context, token *domain.RefreshToken) error
	// RevokeFamily thu hồi mọi token chưa thu hồi của phiên.
	RevokeFamily(ctx context.Context, familyID string, now time.Time) error
	// RevokeAccount thu hồi mọi token chưa thu hồi của tài khoản, mọi phiên.
	RevokeAccount(ctx context.Context, accountID string, now time.Time) error
	// RevokeOtherSessions thu hồi mọi token chưa thu hồi của tài khoản trừ phiên keepFamilyID.
	RevokeOtherSessions(ctx context.Context, accountID, keepFamilyID string, now time.Time) error
}

// AddressRepository lưu aggregate Address; mọi method chạy trong UnitOfWork.Do, sau khi đã khoá tài khoản sở hữu (tuần tự
// thao tác trên sổ địa chỉ của một tài khoản).
type AddressRepository interface {
	// GetForUpdate tải và khoá địa chỉ; found = false nếu không có.
	GetForUpdate(ctx context.Context, id string) (address *domain.Address, found bool, err error)
	// Count đếm địa chỉ của tài khoản.
	Count(ctx context.Context, accountID string) (int, error)
	// ClearDefault bỏ cờ mặc định của mọi địa chỉ khác keepID của tài khoản (gọi trước khi lưu địa chỉ mặc định mới).
	ClearDefault(ctx context.Context, accountID, keepID string) error
	// Add lưu địa chỉ mới.
	Add(ctx context.Context, address *domain.Address) error
	// Update lưu địa chỉ đã tải nếu version trong DB vẫn bằng address.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, address *domain.Address) error
	// Remove xoá địa chỉ.
	Remove(ctx context.Context, address *domain.Address) error
}

// RoleRepository đọc danh mục vai trò (chỉ đọc; vai trò do migration/seed quản).
type RoleRepository interface {
	// GetByCode tải vai trò kèm mã quyền; found = false nếu không có.
	GetByCode(ctx context.Context, code string) (role *domain.Role, found bool, err error)
	// Codes trả id → mã của mọi vai trò (cho ảnh chụp audit).
	Codes(ctx context.Context) (map[string]string, error)
}

// PermissionReader đọc quyền hiệu lực cho claim perms của access token (spec §3.6), trong transaction của lệnh đang chạy.
type PermissionReader interface {
	// ForAccount gom hợp mã quyền từ mọi phân công của tài khoản theo phạm vi ("*", "wh:n", "farm:n"), không trùng, sắp ordinal.
	ForAccount(ctx context.Context, accountID string) (map[string][]string, error)
}

// PasswordVerification là kết quả so khớp mật khẩu với bản băm đã lưu.
type PasswordVerification int

// Kết quả so khớp mật khẩu.
const (
	// PasswordFailed: sai mật khẩu hoặc bản băm không hợp lệ.
	PasswordFailed PasswordVerification = iota
	// PasswordMatched: đúng mật khẩu.
	PasswordMatched
	// PasswordRehashNeeded: đúng mật khẩu nhưng bản băm dùng tham số/cách chuẩn hoá cũ: băm lại và lưu.
	PasswordRehashNeeded
)

// PasswordHasher băm và kiểm mật khẩu (spec §3.1); cài đặt không bao giờ log mật khẩu hay bản băm.
type PasswordHasher interface {
	// Hash băm password (đã qua domain.ValidatePassword) với salt ngẫu nhiên, trả chuỗi PHC.
	Hash(password string) (string, error)
	// Verify so khớp password với hash, thời gian không phụ thuộc vị trí sai; bản băm hỏng trả PasswordFailed.
	Verify(hash, password string) PasswordVerification
}

// SecretProtector mã hoá secret TOTP trước khi lưu, gắn với tài khoản (chép ciphertext sang tài khoản khác thì không giải mã được).
type SecretProtector interface {
	// Protect mã hoá secret của accountID.
	Protect(accountID string, secret []byte) ([]byte, error)
	// Unprotect giải mã; lỗi khi ciphertext hỏng, bị sửa hoặc thuộc tài khoản khác (lỗi dữ liệu, không phải sai mã).
	Unprotect(accountID string, encrypted []byte) ([]byte, error)
}

// AccessTokenClaims là nội dung access token (spec §3.2).
type AccessTokenClaims struct {
	// Subject là id tài khoản (sub); Kind là "customer" hoặc "staff".
	Subject string
	Kind    string
	// Permissions là phạm vi → mã quyền (perms).
	Permissions map[string][]string
	// AuthenticatedAt (auth_time) và AuthenticationMethods (amr) lấy từ phiên.
	AuthenticatedAt       time.Time
	AuthenticationMethods []string
}

// AccessTokenIssuer ký access token JWT ES256 hạn domain.AccessTokenLifetime bằng khoá hiện hành.
type AccessTokenIssuer interface {
	// Issue ký token cho claims, trả token compact và hạn.
	Issue(claims AccessTokenClaims) (token string, expiresAt time.Time, err error)
}

// JSONWebKey là phần công khai của một khoá ký EC P-256 (RFC 7517).
type JSONWebKey struct {
	KeyType, Curve, Use, Algorithm, KeyID, X, Y string
}

// SigningKeys công bố khoá ký đang dùng.
type SigningKeys interface {
	// PublishedKeys trả khoá công khai đang công bố (trước, hiện tại, kế tiếp), mới nhất trước.
	PublishedKeys() []JSONWebKey
}

// EmailMessage là một email văn bản thuần.
type EmailMessage struct {
	To, Subject, Body string
}

// EmailSender gửi email (spec §7.3, provider chờ OPEN-04): dev/staging SMTP + Mailpit, test dùng fake. Lỗi gửi trả error:
// lệnh đang chạy rollback, khách thử lại.
type EmailSender interface {
	Send(ctx context.Context, message EmailMessage) error
}

// EmailLinks là địa chỉ trang của shop dùng trong email; link = địa chỉ + "?token=".
type EmailLinks struct {
	// VerifyEmailURL là trang xác minh email; ResetPasswordURL là trang đặt lại mật khẩu (URL tuyệt đối, không query).
	VerifyEmailURL, ResetPasswordURL string
}

// ExternalIdentity là danh tính provider xác nhận sau khi đổi code.
type ExternalIdentity struct {
	// Subject là id ổn định phía provider; Email rỗng nếu không có; EmailVerified là provider khẳng định đã xác minh.
	Subject       string
	Email         string
	EmailVerified bool
}

// ExternalIdentityProvider đổi authorization code + PKCE verifier lấy danh tính ở provider (spec §3.3, §7.3). Dev/test dùng
// fake, production từ chối fake.
type ExternalIdentityProvider interface {
	// Name trả mã provider ("google", "facebook").
	Name() string
	// Exchange đổi code (dùng một lần) lấy danh tính; ok = false khi provider từ chối hoặc không gọi được.
	Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (identity ExternalIdentity, ok bool)
}

// EventPublisher ghi sự kiện tích hợp (struct trong contracts) để gửi sau khi transaction commit (outbox).
type EventPublisher interface {
	Publish(ctx context.Context, messageType string, event any) error
}
