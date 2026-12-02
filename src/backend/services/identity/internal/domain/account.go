// Package domain chứa aggregate của service identity (tài khoản, vai trò, refresh token, bộ đếm nhập sai): bất biến và chuyển
// trạng thái, không I/O (spec §5.1). Chỉ import stdlib và pkg thuần.
package domain

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Kind là loại tài khoản (cột kind, claim kind của access token).
type Kind string

// Các loại tài khoản; mã chữ cố định trong DB, token và hợp đồng sự kiện.
const (
	KindCustomer Kind = "customer"
	KindStaff    Kind = "staff"
)

// ParseKind đọc mã loại tài khoản lưu trong DB; mã lạ là dữ liệu hỏng (lỗi kỹ thuật, không phải lỗi nghiệp vụ).
func ParseKind(code string) (Kind, error) {
	switch Kind(code) {
	case KindCustomer, KindStaff:
		return Kind(code), nil
	}
	return "", fmt.Errorf("domain: kind không hợp lệ: %q", code)
}

// Hằng của tài khoản (spec §3.1, §3.3, §3.4, §6.6).
const (
	// DefaultTimeZone là múi giờ mặc định của tài khoản mới.
	DefaultTimeZone = "Asia/Ho_Chi_Minh"
	// EmailVerificationLifetime là thời hạn mã/link xác minh email (CFG-21).
	EmailVerificationLifetime = 10 * time.Minute
	// PasswordResetLifetime là thời hạn link đặt lại mật khẩu.
	PasswordResetLifetime = 30 * time.Minute
	// ExternalLinkLifetime là thời hạn yêu cầu liên kết danh tính (và mã email của nó).
	ExternalLinkLifetime = 10 * time.Minute
	// MaxFailedAttempts là số lần nhập sai mã (xác minh email, liên kết) trước khi mã/yêu cầu bị huỷ.
	MaxFailedAttempts = 5
	// MaxLinkCodesSent là số lần gửi mã tối đa cho một yêu cầu liên kết.
	MaxLinkCodesSent = 5
	// localeMaxLength chặn chuỗi locale dài trước regex và audit (finding 173.131).
	localeMaxLength = 35
	// timeZoneMaxLength khớp CHECK của cột time_zone.
	timeZoneMaxLength = 64
)

// ExternalProviders là provider đăng nhập xã hội được hỗ trợ (spec §3.3).
var ExternalProviders = []string{"google", "facebook"}

var (
	usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,50}$`)
	phonePattern    = regexp.MustCompile(`^\+?[0-9][0-9 .-]{7,19}$`)
	localePattern   = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	timeZonePattern = regexp.MustCompile(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+)*$`)
)

// MFA là secret TOTP của tài khoản (bảng mfa_totp). ConfirmedAt zero = đang chờ xác nhận; mọi bước ≤ LastUsedStep bị từ chối.
type MFA struct {
	// SecretEncrypted là secret đã mã hoá (AES-GCM, AAD là id tài khoản) bởi tầng integrations.
	SecretEncrypted []byte
	ConfirmedAt     time.Time
	LastUsedStep    int64
	HasLastUsedStep bool
}

// RecoveryCode là mã khôi phục MFA (bảng mfa_recovery_code): chỉ lưu SHA-256, UsedAt khác zero = đã dùng.
type RecoveryCode struct {
	Hash   []byte
	UsedAt time.Time
}

// EmailVerification là mã + link xác minh email đang chờ (bảng email_verification), chỉ lưu bản băm.
type EmailVerification struct {
	CodeHash       []byte
	TokenHash      []byte
	ExpiresAt      time.Time
	FailedAttempts int32
}

// PasswordReset là link đặt lại mật khẩu đang chờ (bảng password_reset), chỉ lưu bản băm token.
type PasswordReset struct {
	TokenHash []byte
	ExpiresAt time.Time
}

// ExternalLinkRequest là yêu cầu liên kết danh tính Google/Facebook chờ xác minh (bảng external_link_request, spec §3.3):
// provider trả email trùng tài khoản có sẵn nên không tự gộp. CodeHash nil = chưa gửi mã.
type ExternalLinkRequest struct {
	Provider       string
	Subject        string
	TokenHash      []byte
	CodeHash       []byte
	ExpiresAt      time.Time
	FailedAttempts int32
	CodesSent      int32
}

// Assignment là phân công một vai trò trong một phạm vi (bảng role_assignment); GrantedBy rỗng với phân công do seed tạo.
type Assignment struct {
	RoleID    string
	Scope     string
	GrantedBy string
}

// ExternalLogin là danh tính Google/Facebook đã liên kết (bảng external_login); một danh tính chỉ thuộc một tài khoản.
type ExternalLogin struct {
	Provider string
	Subject  string
}

// AccountState là dữ liệu lưu của Account (chuỗi rỗng / time zero / nil = NULL hoặc không có), dùng để dựng lại và ghi.
type AccountState struct {
	ID                  string
	Kind                Kind
	Email               string
	Username            string
	PasswordHash        string
	EmailVerifiedAt     time.Time
	Locale              string
	TimeZone            string
	FullName            string
	Phone               string
	Version             int64
	MFA                 *MFA
	RecoveryCodes       []RecoveryCode
	EmailVerification   *EmailVerification
	PasswordReset       *PasswordReset
	ExternalLinkRequest *ExternalLinkRequest
	Assignments         []Assignment
	ExternalLogins      []ExternalLogin
}

// Account là tài khoản khách hoặc nhân viên (spec §3.1) kèm MFA TOTP, mã khôi phục, xác minh email, đặt lại mật khẩu, liên kết
// xã hội và phân công vai trò. Thay đổi phải tải bằng GetForUpdate (khoá dòng) để request song song không chồng nhau.
// Trường không export: chỉ đổi qua method; method ghi Event cho audit.
type Account struct {
	state  AccountState
	events []Event

	addedAssignments, removedAssignments []Assignment
	addedLogins, removedLogins           []ExternalLogin
}

// RestoreAccount dựng lại tài khoản đã lưu; chỉ repository dùng, không kiểm lại bất biến.
func RestoreAccount(state AccountState) *Account { return &Account{state: cloneState(state)} }

// State trả bản sao dữ liệu để lưu.
func (account *Account) State() AccountState { return cloneState(account.state) }

// AssignmentChanges trả phân công thêm và bớt kể từ lúc tải (repository chỉ ghi phần thay đổi: mỗi dòng role_assignment
// thay đổi kích hoạt trigger thu hồi phiên).
func (account *Account) AssignmentChanges() (added, removed []Assignment) {
	return slices.Clone(account.addedAssignments), slices.Clone(account.removedAssignments)
}

// ExternalLoginChanges trả danh tính liên kết thêm và gỡ kể từ lúc tải.
func (account *Account) ExternalLoginChanges() (added, removed []ExternalLogin) {
	return slices.Clone(account.addedLogins), slices.Clone(account.removedLogins)
}

// PullEvents trả các event đã ghi nhận và xoá danh sách (app ghi audit một lần).
func (account *Account) PullEvents() []Event {
	events := account.events
	account.events = nil
	return events
}

func cloneState(state AccountState) AccountState {
	clone := state
	if state.MFA != nil {
		mfa := *state.MFA
		clone.MFA = &mfa
	}
	if state.EmailVerification != nil {
		verification := *state.EmailVerification
		clone.EmailVerification = &verification
	}
	if state.PasswordReset != nil {
		reset := *state.PasswordReset
		clone.PasswordReset = &reset
	}
	if state.ExternalLinkRequest != nil {
		request := *state.ExternalLinkRequest
		clone.ExternalLinkRequest = &request
	}
	clone.RecoveryCodes = slices.Clone(state.RecoveryCodes)
	clone.Assignments = slices.Clone(state.Assignments)
	clone.ExternalLogins = slices.Clone(state.ExternalLogins)
	return clone
}

// RegisterAccount tạo tài khoản mới id (UUIDv7 do app sinh) loại kind với email và/hoặc username (bỏ khoảng trắng hai đầu,
// chữ thường; rỗng = không có) và passwordHash (rỗng = chưa có mật khẩu). Ghi event AccountRegistered (không mang PII).
// Trả ErrLoginRequired, ErrInvalidEmail hoặc ErrInvalidUsername. Trùng email/username do UNIQUE của DB chặn.
func RegisterAccount(id string, kind Kind, email, username, passwordHash string) (*Account, error) {
	email, username = NormalizeLogin(email), NormalizeLogin(username)
	if email == "" && username == "" {
		return nil, ErrLoginRequired
	}
	if email != "" && !validEmail(email) {
		return nil, ErrInvalidEmail
	}
	if username != "" && (!usernamePattern.MatchString(username) || IsPhoneLike(username)) {
		return nil, ErrInvalidUsername
	}
	account := &Account{state: AccountState{ID: id, Kind: kind, Email: email, Username: username, PasswordHash: passwordHash,
		TimeZone: DefaultTimeZone}}
	account.raise(ActionAccountRegistered, AccountEventPayload{AccountID: id, Kind: kind})
	return account, nil
}

// RegisterExternalAccount tạo tài khoản khách id từ lần đăng nhập Google/Facebook đầu tiên: không mật khẩu, email đã xác minh
// lúc now (provider đã xác minh), liên kết danh tính (provider, subject). Người gọi kiểm trước email chưa thuộc tài khoản nào
// (trùng email không tự gộp, spec §3.3). Trả ErrInvalidEmail; provider lạ hoặc subject rỗng là lỗi lập trình (lỗi kỹ thuật).
func RegisterExternalAccount(id, provider, subject, email string, now time.Time) (*Account, error) {
	if err := validExternal(provider, subject); err != nil {
		return nil, err
	}
	account, err := RegisterAccount(id, KindCustomer, email, "", "")
	if err != nil {
		return nil, err
	}
	account.state.EmailVerifiedAt = now
	login := ExternalLogin{Provider: provider, Subject: subject}
	account.state.ExternalLogins = append(account.state.ExternalLogins, login)
	account.addedLogins = append(account.addedLogins, login)
	return account, nil
}

func validExternal(provider, subject string) error {
	if !slices.Contains(ExternalProviders, provider) || subject == "" {
		return fmt.Errorf("domain: provider %q hoặc subject không hợp lệ", provider)
	}
	return nil
}

func validEmail(email string) bool {
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email && address.Name == ""
}

// NormalizeLogin chuẩn hoá định danh đăng nhập như lúc lưu: bỏ khoảng trắng hai đầu, chữ thường.
func NormalizeLogin(identifier string) string { return strings.ToLower(strings.TrimSpace(identifier)) }

// IsPhoneLike cho biết định danh đã chuẩn hoá có dạng số điện thoại (username dạng này bị từ chối khi đăng ký để không lẫn với
// đăng nhập bằng số điện thoại).
func IsPhoneLike(login string) bool { return phonePattern.MatchString(login) }

// ID trả định danh tài khoản.
func (account *Account) ID() string { return account.state.ID }

// Kind trả loại tài khoản.
func (account *Account) Kind() Kind { return account.state.Kind }

// Email trả email đã chuẩn hoá, rỗng nếu không có.
func (account *Account) Email() string { return account.state.Email }

// PasswordHash trả chuỗi PHC Argon2id, rỗng khi tài khoản chỉ đăng nhập xã hội.
func (account *Account) PasswordHash() string { return account.state.PasswordHash }

// EmailVerified cho biết email đã xác minh.
func (account *Account) EmailVerified() bool { return !account.state.EmailVerifiedAt.IsZero() }

// Version trả phiên bản lúc tải (optimistic concurrency); repository tăng khi cập nhật.
func (account *Account) Version() int64 { return account.state.Version }

// Label trả nhãn hiển thị trong authenticator: email, không có thì username, không có nữa thì id.
func (account *Account) Label() string {
	switch {
	case account.state.Email != "":
		return account.state.Email
	case account.state.Username != "":
		return account.state.Username
	}
	return account.state.ID
}

// HasMFA cho biết MFA đã xác nhận.
func (account *Account) HasMFA() bool {
	return account.state.MFA != nil && !account.state.MFA.ConfirmedAt.IsZero()
}

// HasPendingMFA cho biết đã bắt đầu đăng ký MFA nhưng chưa xác nhận.
func (account *Account) HasPendingMFA() bool {
	return account.state.MFA != nil && account.state.MFA.ConfirmedAt.IsZero()
}

// MFASecretEncrypted trả secret TOTP đã mã hoá (đang chờ hoặc đã bật), nil nếu chưa đăng ký.
func (account *Account) MFASecretEncrypted() []byte {
	if account.state.MFA == nil {
		return nil
	}
	return account.state.MFA.SecretEncrypted
}

// ExternalLinkProvider trả provider của yêu cầu liên kết đang chờ, rỗng nếu không có.
func (account *Account) ExternalLinkProvider() string {
	if account.state.ExternalLinkRequest == nil {
		return ""
	}
	return account.state.ExternalLinkRequest.Provider
}

// HasAssignment cho biết tài khoản có phân công roleID ở scope.
func (account *Account) HasAssignment(roleID, scope string) bool {
	return slices.ContainsFunc(account.state.Assignments, func(assignment Assignment) bool {
		return assignment.RoleID == roleID && assignment.Scope == scope
	})
}

func (account *Account) raise(action string, payload any) {
	account.events = append(account.events, Event{Action: action, AggregateType: AccountAggregateType, AggregateID: account.state.ID, Payload: payload})
}

func (account *Account) idPayload() AccountEventPayload {
	return AccountEventPayload{AccountID: account.state.ID}
}

// Rehash thay bản băm mật khẩu bằng bản băm tham số mới của cùng mật khẩu (băm lại khi đăng nhập đúng).
func (account *Account) Rehash(passwordHash string) { account.state.PasswordHash = passwordHash }

// ChangePreferences đổi locale (BCP 47, phần ngôn ngữ không phân biệt hoa thường; rỗng = bỏ chọn) và múi giờ IANA có thật
// (vd. Europe/Berlin; không nhận mã Windows hay GMT+7). isKnownTimeZone do app cung cấp (time.LoadLocation). Có thay đổi thì ghi
// AccountPreferencesChanged. Trả ErrInvalidLocale hoặc ErrInvalidTimeZone. Không kiểm locale có đang bật ở localization.
func (account *Account) ChangePreferences(locale, timeZone string, isKnownTimeZone func(string) bool) error {
	locale = strings.TrimSpace(locale)
	if locale != "" {
		if len(locale) > localeMaxLength {
			return ErrInvalidLocale
		}
		locale = normalizeLocale(locale)
		if !localePattern.MatchString(locale) {
			return ErrInvalidLocale
		}
	}
	if timeZone == "" || len(timeZone) > timeZoneMaxLength || timeZone == "Local" || !timeZonePattern.MatchString(timeZone) || !isKnownTimeZone(timeZone) {
		return ErrInvalidTimeZone
	}
	if locale == account.state.Locale && timeZone == account.state.TimeZone {
		return nil
	}
	account.state.Locale, account.state.TimeZone = locale, timeZone
	account.raise(ActionAccountPreferencesChanged, PreferencesChangedPayload{AccountID: account.state.ID, Locale: locale, TimeZone: timeZone})
	return nil
}

// normalizeLocale đổi phần ngôn ngữ chữ thường (EN → en), giữ nguyên phần sau (zh-Hant).
func normalizeLocale(locale string) string {
	if index := strings.IndexByte(locale, '-'); index > 0 {
		return strings.ToLower(locale[:index]) + locale[index:]
	}
	return strings.ToLower(locale)
}

// EmailVerificationSecret là mã 6 chữ số và token link vừa cấp, chỉ dùng để gửi email (không lưu).
type EmailVerificationSecret struct {
	Code      string
	Token     string
	ExpiresAt time.Time
}

// IssueEmailVerification cấp mã 6 chữ số + token link mới (thay cặp cũ), hết hạn sau EmailVerificationLifetime kể từ now.
// Trả ErrEmailVerificationUnavailable khi tài khoản không có email hoặc đã xác minh.
func (account *Account) IssueEmailVerification(now time.Time) (EmailVerificationSecret, error) {
	if account.state.Email == "" || account.EmailVerified() {
		return EmailVerificationSecret{}, ErrEmailVerificationUnavailable
	}
	code, token := newSixDigitCode(), newToken()
	expiresAt := now.Add(EmailVerificationLifetime)
	account.state.EmailVerification = &EmailVerification{CodeHash: account.hashCode(code), TokenHash: HashToken(token), ExpiresAt: expiresAt}
	return EmailVerificationSecret{Code: code, Token: token, ExpiresAt: expiresAt}, nil
}

// VerifyEmail xác minh email bằng token của link (ưu tiên) hoặc mã 6 chữ số lúc now. Đã xác minh từ trước → nil, không đổi gì.
// Sai thì tăng bộ đếm, tới MaxFailedAttempts thì huỷ mã: người gọi phải lưu tài khoản dù trả lỗi. Đúng thì ghi EmailVerified.
// Trả ErrInvalidEmailVerification khi sai, hết hạn hoặc không có mã chờ.
func (account *Account) VerifyEmail(code, token string, now time.Time) error {
	if account.EmailVerified() {
		return nil
	}
	pending := account.state.EmailVerification
	if pending == nil || !pending.ExpiresAt.After(now) {
		return ErrInvalidEmailVerification
	}
	var matched bool
	if token != "" {
		matched = subtle.ConstantTimeCompare(HashToken(token), pending.TokenHash) == 1
	} else {
		matched = code != "" && subtle.ConstantTimeCompare(account.hashCode(code), pending.CodeHash) == 1
	}
	if !matched {
		pending.FailedAttempts++
		if pending.FailedAttempts >= MaxFailedAttempts {
			account.state.EmailVerification = nil
		}
		return ErrInvalidEmailVerification
	}
	account.markEmailVerified(now)
	return nil
}

func (account *Account) markEmailVerified(now time.Time) {
	account.state.EmailVerifiedAt = now
	account.state.EmailVerification = nil
	account.raise(ActionEmailVerified, account.idPayload())
}

// claimByEmailOwner xác minh email khi chủ email vừa chứng minh sở hữu trên tài khoản chưa xác minh (có thể do người khác đăng
// ký trước bằng email này): xoá MFA, mã khôi phục và link đặt lại mà người kia có thể đã đặt, để họ không giữ được tài khoản.
func (account *Account) claimByEmailOwner(now time.Time) {
	if account.state.MFA != nil {
		account.state.MFA = nil
		account.state.RecoveryCodes = nil
		account.raise(ActionMFADisabled, account.idPayload())
	}
	account.state.PasswordReset = nil
	account.markEmailVerified(now)
}

// PasswordResetSecret là token link đặt lại mật khẩu vừa cấp, chỉ dùng để gửi email (không lưu).
type PasswordResetSecret struct {
	Token     string
	ExpiresAt time.Time
}

// IssuePasswordReset cấp link đặt lại mới (thay link cũ), hết hạn sau PasswordResetLifetime kể từ now; false khi tài khoản
// không có email.
func (account *Account) IssuePasswordReset(now time.Time) (PasswordResetSecret, bool) {
	if account.state.Email == "" {
		return PasswordResetSecret{}, false
	}
	token := newToken()
	expiresAt := now.Add(PasswordResetLifetime)
	account.state.PasswordReset = &PasswordReset{TokenHash: HashToken(token), ExpiresAt: expiresAt}
	return PasswordResetSecret{Token: token, ExpiresAt: expiresAt}, true
}

// ResetPassword đặt passwordHash (mật khẩu đã qua ValidatePassword) bằng token của link đang chờ (dùng một lần) lúc now và ghi
// PasswordResetCompleted. Link tới được email chứng minh sở hữu email: tài khoản chưa xác minh thành đã xác minh và mất MFA,
// mã khôi phục, yêu cầu liên kết đang chờ (chặn chiếm trước tài khoản). Người gọi phải thu hồi mọi refresh token. Trả
// ErrInvalidPasswordReset khi sai, hết hạn hoặc không có link.
func (account *Account) ResetPassword(token, passwordHash string, now time.Time) error {
	pending := account.state.PasswordReset
	if pending == nil || !pending.ExpiresAt.After(now) || subtle.ConstantTimeCompare(HashToken(token), pending.TokenHash) != 1 {
		return ErrInvalidPasswordReset
	}
	account.state.PasswordHash = passwordHash
	account.state.PasswordReset = nil
	if !account.EmailVerified() {
		account.state.ExternalLinkRequest = nil
		account.claimByEmailOwner(now)
	}
	account.raise(ActionPasswordResetCompleted, account.idPayload())
	return nil
}

// RecordLoginFailure ghi nhận một lần đăng nhập sai mật khẩu vào tài khoản có thật (chỉ audit).
func (account *Account) RecordLoginFailure() { account.raise(ActionLoginFailed, account.idPayload()) }

// RecordSessionRevoked ghi nhận phiên familyID bị thu hồi vì reason ("logout", "reuse" hoặc "mfa") (audit).
func (account *Account) RecordSessionRevoked(familyID, reason string) {
	account.raise(ActionSessionRevoked, SessionRevokedPayload{AccountID: account.state.ID, FamilyID: familyID, Reason: reason})
}

// BeginMFAEnrollment bắt đầu (hoặc làm lại) đăng ký MFA với secret mới đã mã hoá. Trả ErrMFAAlreadyEnrolled nếu MFA đã bật.
func (account *Account) BeginMFAEnrollment(secretEncrypted []byte) error {
	if account.HasMFA() {
		return ErrMFAAlreadyEnrolled
	}
	account.state.MFA = &MFA{SecretEncrypted: slices.Clone(secretEncrypted)}
	return nil
}

// ConfirmMFA bật MFA khi code khớp secret đang chờ (đã giải mã) lúc now, cấp RecoveryCodeCount mã khôi phục mới (thay bộ cũ,
// chỉ lộ một lần) và ghi MfaEnabled. Trả ErrMFANotEnrolled nếu chưa bắt đầu đăng ký, ErrInvalidMFACode nếu sai mã.
func (account *Account) ConfirmMFA(secret []byte, code string, now time.Time) ([]string, error) {
	pending := account.state.MFA
	if pending == nil || !pending.ConfirmedAt.IsZero() {
		return nil, ErrMFANotEnrolled
	}
	step, matched := MatchTOTP(secret, strings.TrimSpace(code), now, 0, false)
	if !matched {
		return nil, ErrInvalidMFACode
	}
	pending.ConfirmedAt, pending.LastUsedStep, pending.HasLastUsedStep = now, step, true
	codes := make([]string, RecoveryCodeCount)
	account.state.RecoveryCodes = make([]RecoveryCode, RecoveryCodeCount)
	for i := range codes {
		codes[i] = NewRecoveryCode()
		normalized, _ := NormalizeRecoveryCode(codes[i])
		account.state.RecoveryCodes[i] = RecoveryCode{Hash: HashRecoveryCode(normalized)}
	}
	account.raise(ActionMFAEnabled, account.idPayload())
	return codes, nil
}

// DisableMFA xoá secret TOTP và mọi mã khôi phục (bật lại phải đăng ký từ đầu), ghi MfaDisabled. Xác thực lại do route kiểm
// trước. Trả ErrMFARequiredForStaff với nhân viên, ErrMFANotEnrolled khi chưa bật.
func (account *Account) DisableMFA() error {
	if account.state.Kind == KindStaff {
		return ErrMFARequiredForStaff
	}
	if !account.HasMFA() {
		return ErrMFANotEnrolled
	}
	account.state.MFA = nil
	account.state.RecoveryCodes = nil
	account.raise(ActionMFADisabled, account.idPayload())
	return nil
}

// VerifyMFA kiểm mã TOTP 6 chữ số (chống phát lại bước đã dùng) hoặc mã khôi phục (không phân biệt hoa thường, bỏ gạch nối;
// mỗi mã dùng một lần) với secret đã giải mã lúc now. Trả ErrMFANotEnrolled hoặc ErrInvalidMFACode.
func (account *Account) VerifyMFA(secret []byte, code string, now time.Time) error {
	mfa := account.state.MFA
	if mfa == nil || mfa.ConfirmedAt.IsZero() {
		return ErrMFANotEnrolled
	}
	input := strings.TrimSpace(code)
	if len(input) == 6 {
		step, matched := MatchTOTP(secret, input, now, mfa.LastUsedStep, mfa.HasLastUsedStep)
		if !matched {
			return ErrInvalidMFACode
		}
		mfa.LastUsedStep, mfa.HasLastUsedStep = step, true
		return nil
	}
	normalized, ok := NormalizeRecoveryCode(input)
	if !ok {
		return ErrInvalidMFACode
	}
	hash := HashRecoveryCode(normalized)
	for i := range account.state.RecoveryCodes {
		recovery := &account.state.RecoveryCodes[i]
		if recovery.UsedAt.IsZero() && subtle.ConstantTimeCompare(recovery.Hash, hash) == 1 {
			recovery.UsedAt = now
			return nil
		}
	}
	return ErrInvalidMFACode
}

// Grant gán role ở scope (đã kiểm IsValidScope) do actorID thực hiện; roleCodes ánh xạ id → mã của mọi vai trò cho ảnh chụp.
// Trả true và ghi RoleAssignmentGranted (phân công trước/sau) nếu đã gán, false nếu đã có (không đổi gì, không audit).
// Trả ErrAssignmentKindMismatch khi vai trò không áp dụng cho loại tài khoản.
func (account *Account) Grant(role *Role, scope, actorID string, roleCodes map[string]string) (bool, error) {
	if role.Kind() != account.state.Kind {
		return false, ErrAssignmentKindMismatch
	}
	if account.HasAssignment(role.ID(), scope) {
		return false, nil
	}
	before := account.snapshot(roleCodes)
	assignment := Assignment{RoleID: role.ID(), Scope: scope, GrantedBy: actorID}
	account.state.Assignments = append(account.state.Assignments, assignment)
	account.addedAssignments = append(account.addedAssignments, assignment)
	account.raise(ActionRoleAssignmentGranted, AssignmentChangedPayload{Role: role.Code(), Scope: scope, Before: before, After: account.snapshot(roleCodes)})
	return true, nil
}

// Revoke thu hồi phân công role ở scope và ghi RoleAssignmentRevoked (phân công trước/sau). Trả ErrAssignmentNotFound khi không
// có phân công đó.
func (account *Account) Revoke(role *Role, scope string, roleCodes map[string]string) error {
	index := slices.IndexFunc(account.state.Assignments, func(assignment Assignment) bool {
		return assignment.RoleID == role.ID() && assignment.Scope == scope
	})
	if index < 0 {
		return ErrAssignmentNotFound
	}
	before := account.snapshot(roleCodes)
	removed := account.state.Assignments[index]
	account.state.Assignments = slices.Delete(account.state.Assignments, index, index+1)
	account.removedAssignments = append(account.removedAssignments, removed)
	account.raise(ActionRoleAssignmentRevoked, AssignmentChangedPayload{Role: role.Code(), Scope: scope, Before: before, After: account.snapshot(roleCodes)})
	return nil
}

// snapshot trả phân công hiện tại theo mã vai trò, sắp ordinal (như COLLATE "C") để ảnh chụp ổn định.
func (account *Account) snapshot(roleCodes map[string]string) []AssignmentItem {
	items := make([]AssignmentItem, 0, len(account.state.Assignments))
	for _, assignment := range account.state.Assignments {
		code, ok := roleCodes[assignment.RoleID]
		if !ok {
			code = assignment.RoleID
		}
		items = append(items, AssignmentItem{Role: code, Scope: assignment.Scope})
	}
	slices.SortFunc(items, func(left, right AssignmentItem) int {
		if result := strings.Compare(left.Role, right.Role); result != 0 {
			return result
		}
		return strings.Compare(left.Scope, right.Scope)
	})
	return items
}

// RequestExternalLink ghi yêu cầu liên kết danh tính (provider, subject) có email trùng tài khoản này (thay yêu cầu cũ), hết hạn
// sau ExternalLinkLifetime kể từ now; không liên kết gì cho tới khi xác minh (spec §3.3). Trả link token thô để BFF giữ (chỉ lưu
// bản băm). Provider lạ hoặc subject rỗng là lỗi lập trình.
func (account *Account) RequestExternalLink(provider, subject string, now time.Time) (string, error) {
	if err := validExternal(provider, subject); err != nil {
		return "", err
	}
	token := newToken()
	account.state.ExternalLinkRequest = &ExternalLinkRequest{Provider: provider, Subject: subject, TokenHash: HashToken(token),
		ExpiresAt: now.Add(ExternalLinkLifetime)}
	return token, nil
}

func (request *ExternalLinkRequest) matches(token string, now time.Time) bool {
	return request.ExpiresAt.After(now) && subtle.ConstantTimeCompare(HashToken(token), request.TokenHash) == 1
}

// IssueExternalLinkCode cấp mã 6 chữ số mới (thay mã cũ) để gửi tới email của tài khoản, xác minh yêu cầu liên kết token lúc now.
// Trả ErrInvalidSocialLink khi token sai/hết hạn hoặc tài khoản không có email, ErrSocialLinkCodeThrottled khi đã gửi
// MaxLinkCodesSent lần.
func (account *Account) IssueExternalLinkCode(token string, now time.Time) (string, error) {
	pending := account.state.ExternalLinkRequest
	if account.state.Email == "" || pending == nil || !pending.matches(token, now) {
		return "", ErrInvalidSocialLink
	}
	if pending.CodesSent >= MaxLinkCodesSent {
		return "", ErrSocialLinkCodeThrottled
	}
	code := newSixDigitCode()
	pending.CodeHash = account.hashCode(code)
	pending.CodesSent++
	return code, nil
}

// ConfirmExternalLinkByCode liên kết danh tính đang chờ khi code gửi tới email của tài khoản đúng; trả provider vừa liên kết và
// ghi ExternalLoginLinked. Sai mã thì tăng bộ đếm, tới MaxFailedAttempts thì huỷ yêu cầu: người gọi phải lưu dù trả lỗi.
// Tài khoản chưa xác minh email thì thành đã xác minh và bị xoá mật khẩu, MFA, mã khôi phục (chống chiếm trước): người gọi phải thu hồi mọi refresh
// token khi trước đó chưa xác minh. Trả ErrInvalidSocialLink khi token hoặc mã sai, hết hạn, chưa gửi mã.
func (account *Account) ConfirmExternalLinkByCode(token, code string, now time.Time) (string, error) {
	pending := account.state.ExternalLinkRequest
	if pending == nil || pending.CodeHash == nil || !pending.matches(token, now) {
		return "", ErrInvalidSocialLink
	}
	if code == "" || subtle.ConstantTimeCompare(account.hashCode(code), pending.CodeHash) != 1 {
		pending.FailedAttempts++
		if pending.FailedAttempts >= MaxFailedAttempts {
			account.state.ExternalLinkRequest = nil
		}
		return "", ErrInvalidSocialLink
	}
	// Mã tới được email chứng minh sở hữu email: tài khoản chưa xác minh (có thể do người khác đăng ký trước bằng email này) thành
	// đã xác minh và mất mật khẩu, MFA đặt trước, như đặt lại mật khẩu.
	if !account.EmailVerified() {
		account.state.PasswordHash = ""
		account.claimByEmailOwner(now)
	}
	return account.link(), nil
}

// ConfirmExternalLink liên kết danh tính đang chờ cho chủ tài khoản vừa đăng nhập lại tài khoản này (người gọi đã kiểm phiên và
// xác thực lại); trả provider vừa liên kết. Mật khẩu của tài khoản chưa xác minh email không chứng minh sở hữu email nên khi đó
// phải dùng mã email. Trả ErrInvalidSocialLink khi token sai, hết hạn, thuộc tài khoản khác hoặc email chưa xác minh.
func (account *Account) ConfirmExternalLink(token string, now time.Time) (string, error) {
	pending := account.state.ExternalLinkRequest
	if !account.EmailVerified() || pending == nil || !pending.matches(token, now) {
		return "", ErrInvalidSocialLink
	}
	return account.link(), nil
}

func (account *Account) link() string {
	pending := account.state.ExternalLinkRequest
	login := ExternalLogin{Provider: pending.Provider, Subject: pending.Subject}
	if !slices.Contains(account.state.ExternalLogins, login) {
		account.state.ExternalLogins = append(account.state.ExternalLogins, login)
		account.addedLogins = append(account.addedLogins, login)
	}
	account.state.ExternalLinkRequest = nil
	account.raise(ActionExternalLoginLinked, ExternalLoginPayload{AccountID: account.state.ID, Provider: login.Provider})
	return login.Provider
}

// UnlinkExternal gỡ danh tính provider đã liên kết (xác thực lại do người gọi kiểm trước) và ghi ExternalLoginUnlinked.
// Trả ErrExternalLoginNotFound khi chưa liên kết, ErrLastLoginMethod khi đó là cách đăng nhập cuối cùng.
func (account *Account) UnlinkExternal(provider string) error {
	index := slices.IndexFunc(account.state.ExternalLogins, func(login ExternalLogin) bool { return login.Provider == provider })
	if index < 0 {
		return ErrExternalLoginNotFound
	}
	if account.state.PasswordHash == "" && len(account.state.ExternalLogins) == 1 {
		return ErrLastLoginMethod
	}
	removed := account.state.ExternalLogins[index]
	account.state.ExternalLogins = slices.Delete(account.state.ExternalLogins, index, index+1)
	account.removedLogins = append(account.removedLogins, removed)
	account.raise(ActionExternalLoginUnlinked, ExternalLoginPayload{AccountID: account.state.ID, Provider: provider})
	return nil
}

// hashCode băm mã 6 chữ số gắn với tài khoản (cùng mã ở tài khoản khác cho bản băm khác): SHA-256("<id không gạch>:<mã>"),
// giữ dạng của bản .NET để mã đang chờ lúc chuyển vẫn dùng được.
func (account *Account) hashCode(code string) []byte {
	hash := sha256.Sum256([]byte(strings.ReplaceAll(account.state.ID, "-", "") + ":" + strings.TrimSpace(code)))
	return hash[:]
}

// HashToken băm token base64url (link xác minh, đặt lại mật khẩu, liên kết) để lưu và tra cứu (SHA-256).
func HashToken(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

// newToken sinh token base64url 256 bit.
func newToken() string { return base64.RawURLEncoding.EncodeToString(randomBytes(32)) }

// newSixDigitCode sinh mã 6 chữ số đều (loại bỏ phần dư để không lệch phân phối).
func newSixDigitCode() string {
	for {
		bytes := randomBytes(4)
		value := uint32(bytes[0])<<24 | uint32(bytes[1])<<16 | uint32(bytes[2])<<8 | uint32(bytes[3])
		if value < 4_294_000_000 { // bội lớn nhất của 1 000 000 ≤ 2^32
			return fmt.Sprintf("%06d", value%1_000_000)
		}
	}
}
