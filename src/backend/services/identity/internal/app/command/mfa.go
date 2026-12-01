package command

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// Lệnh MFA TOTP của người đang đăng nhập (spec §3.5); tài khoản luôn lấy từ access token (sub), không từ body (finding 173.64).

// MFAEnrollment là secret TOTP vừa sinh (Base32 cho nhập tay) và URI otpauth để hiển thị QR; chỉ lộ một lần.
type MFAEnrollment struct {
	Secret, OtpauthURI string
}

// BeginMFAEnrollment sinh secret TOTP mới cho người gọi (thay secret đang chờ nếu có).
type BeginMFAEnrollment struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	protector  app.SecretProtector
}

// NewBeginMFAEnrollment ghép handler từ các port (gọi ở cmd/identity).
func NewBeginMFAEnrollment(unitOfWork app.UnitOfWork, accounts app.AccountRepository, protector app.SecretProtector) *BeginMFAEnrollment {
	return &BeginMFAEnrollment{unitOfWork: unitOfWork, accounts: accounts, protector: protector}
}

// Handle lưu bản mã hoá của secret mới và trả secret + URI. Lỗi domain.ErrUnauthenticated, domain.ErrMFAAlreadyEnrolled.
func (handler *BeginMFAEnrollment) Handle(ctx context.Context) (MFAEnrollment, error) {
	var enrollment MFAEnrollment
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, handler.accounts)
		if err != nil {
			return err
		}
		secret := domain.NewTOTPSecret()
		encrypted, err := handler.protector.Protect(account.ID(), secret)
		if err != nil {
			return err
		}
		if err := account.BeginMFAEnrollment(encrypted); err != nil {
			return err
		}
		if err := saveAccount(ctx, handler.accounts, account); err != nil {
			return err
		}
		base32 := domain.Base32(secret)
		enrollment = MFAEnrollment{Secret: base32, OtpauthURI: domain.OtpauthURI(account.Label(), base32)}
		return nil
	})
	return enrollment, err
}

// validMFACode kiểm dạng mã trước khi mở transaction: mã rỗng hoặc dài bất thường không bị tính là một lần đoán sai.
func validMFACode(code string) error {
	if strings.TrimSpace(code) == "" || tooLong(code, mfaCodeMaxLength) {
		return invalid("Mã xác thực không hợp lệ.")
	}
	return nil
}

// mfaCodeChecker chạy kiểm mã MFA dưới bộ đếm sai của tài khoản người gọi (dùng chung cho xác nhận đăng ký và xác minh).
type mfaCodeChecker struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	throttles  app.LoginThrottleRepository
	protector  app.SecretProtector
	now        app.Clock
}

// run: đang khoá → domain.ErrMFAThrottled; chưa đăng ký đúng trạng thái → domain.ErrMFANotEnrolled; check sai → ghi một lần sai
// (vẫn lưu) và trả lỗi của check; đúng → xoá bộ đếm rồi chạy onSuccess. Secret hỏng (giải mã lỗi) được log và tính như sai mã,
// không trả 500 (finding 173.61). requireConfirmed chọn MFA đã bật (xác minh) hay đang chờ (xác nhận đăng ký).
func (checker mfaCodeChecker) run(ctx context.Context, requireConfirmed bool,
	check func(account *domain.Account, secret []byte) error,
	onSuccess func(ctx context.Context, account *domain.Account) error) error {
	return runKeepingFailure(ctx, checker.unitOfWork, func(ctx context.Context) (error, error) {
		accountID, _, err := callerAccountID(ctx)
		if err != nil {
			return err, nil
		}
		now := checker.now()
		throttle, err := checker.throttles.Lock(ctx, domain.MFAThrottleKey(accountID))
		if err != nil {
			return nil, err
		}
		if throttle.IsLocked(now) {
			return domain.ErrMFAThrottled, nil
		}
		account, found, err := checker.accounts.GetForUpdate(ctx, accountID)
		if err != nil {
			return nil, err
		}
		if !found || (requireConfirmed && !account.HasMFA()) || (!requireConfirmed && !account.HasPendingMFA()) {
			return domain.ErrMFANotEnrolled, nil
		}
		secret, err := checker.protector.Unprotect(accountID, account.MFASecretEncrypted())
		var checkErr error = domain.ErrInvalidMFACode
		if err != nil {
			slog.ErrorContext(ctx, "identity: secret MFA hỏng, không giải mã được", "account_id", accountID, "error", err)
		} else {
			checkErr = check(account, secret)
		}
		if checkErr != nil {
			return checkErr, recordFailure(ctx, checker.throttles, throttle, domain.AccountThreshold, now)
		}
		if err := resetThrottle(ctx, checker.throttles, throttle); err != nil {
			return nil, err
		}
		return nil, onSuccess(ctx, account)
	})
}

// ConfirmMFAEnrollmentInput là mã 6 chữ số từ secret vừa quét.
type ConfirmMFAEnrollmentInput struct {
	Code string
}

// Validate kiểm mã không rỗng, không quá dài. Trả lỗi ValidationFailedCode.
func (input ConfirmMFAEnrollmentInput) Validate() error { return validMFACode(input.Code) }

// ConfirmMFAEnrollment bật MFA khi mã khớp secret đang chờ.
type ConfirmMFAEnrollment struct {
	checker mfaCodeChecker
}

// NewConfirmMFAEnrollment ghép handler từ các port (gọi ở cmd/identity).
func NewConfirmMFAEnrollment(unitOfWork app.UnitOfWork, accounts app.AccountRepository, throttles app.LoginThrottleRepository,
	protector app.SecretProtector, now app.Clock) *ConfirmMFAEnrollment {
	return &ConfirmMFAEnrollment{checker: mfaCodeChecker{unitOfWork: unitOfWork, accounts: accounts, throttles: throttles, protector: protector, now: now}}
}

// Handle trả bộ mã khôi phục mới (chỉ lộ một lần) và ghi audit MfaEnabled. Lỗi domain.ErrUnauthenticated, domain.ErrMFANotEnrolled,
// domain.ErrInvalidMFACode, domain.ErrMFAThrottled.
func (handler *ConfirmMFAEnrollment) Handle(ctx context.Context, input ConfirmMFAEnrollmentInput) ([]string, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	var codes []string
	err := handler.checker.run(ctx, false, func(account *domain.Account, secret []byte) error {
		var err error
		codes, err = account.ConfirmMFA(secret, input.Code, handler.checker.now())
		return err
	}, func(ctx context.Context, account *domain.Account) error {
		return saveAccount(ctx, handler.checker.accounts, account)
	})
	return codes, err
}

// VerifyMFAInput là mã TOTP 6 chữ số hoặc mã khôi phục, và refresh token của phiên hiện tại (tuỳ chọn) để thu hồi khi đạt.
type VerifyMFAInput struct {
	Code, RefreshToken string
}

// Validate kiểm mã không rỗng, không quá dài. Trả lỗi ValidationFailedCode.
func (input VerifyMFAInput) Validate() error { return validMFACode(input.Code) }

// VerifyMFA kiểm yếu tố thứ hai (sau mật khẩu/đăng nhập xã hội) hoặc xác thực lại (step-up) và mở phiên mới.
type VerifyMFA struct {
	checker  mfaCodeChecker
	tokens   app.RefreshTokenRepository
	sessions sessionIssuer
}

// NewVerifyMFA ghép handler từ các port (gọi ở cmd/identity).
func NewVerifyMFA(unitOfWork app.UnitOfWork, accounts app.AccountRepository, throttles app.LoginThrottleRepository, tokens app.RefreshTokenRepository,
	permissions app.PermissionReader, protector app.SecretProtector, issuer app.AccessTokenIssuer, now app.Clock) *VerifyMFA {
	return &VerifyMFA{checker: mfaCodeChecker{unitOfWork: unitOfWork, accounts: accounts, throttles: throttles, protector: protector, now: now},
		tokens: tokens, sessions: sessionIssuer{tokens: tokens, permissions: permissions, issuer: issuer, now: now}}
}

// Handle mở phiên mới với amr của phiên hiện tại thêm "mfa", auth_time = bây giờ. Refresh token cũ chỉ bị thu hồi khi thuộc chính
// tài khoản người gọi (finding 173.170). Lỗi domain.ErrUnauthenticated, domain.ErrMFANotEnrolled, domain.ErrInvalidMFACode,
// domain.ErrMFAThrottled.
func (handler *VerifyMFA) Handle(ctx context.Context, input VerifyMFAInput) (TokenPair, error) {
	if err := input.Validate(); err != nil {
		return TokenPair{}, err
	}
	_, user, err := callerAccountID(ctx)
	if err != nil {
		return TokenPair{}, err
	}
	authMethods := slices.DeleteFunc(slices.Clone(user.AuthenticationMethods), func(method string) bool { return method == "mfa" })
	if len(authMethods) == 0 {
		authMethods = []string{"pwd"}
	}
	authMethods = append(authMethods, "mfa")
	now := handler.checker.now
	var pair TokenPair
	err = handler.checker.run(ctx, true, func(account *domain.Account, secret []byte) error {
		return account.VerifyMFA(secret, input.Code, now())
	}, func(ctx context.Context, account *domain.Account) error {
		if domain.ValidRefreshTokenInput(input.RefreshToken) {
			previous, found, err := handler.tokens.GetForUpdate(ctx, domain.HashRefreshToken(input.RefreshToken))
			if err != nil {
				return err
			}
			if found && !previous.Revoked() && previous.AccountID() == account.ID() {
				if err := handler.tokens.RevokeFamily(ctx, previous.FamilyID(), now()); err != nil {
					return err
				}
				account.RecordSessionRevoked(previous.FamilyID(), "mfa")
			}
		}
		if err := saveAccount(ctx, handler.checker.accounts, account); err != nil {
			return err
		}
		var err error
		pair, err = handler.sessions.open(ctx, account, authMethods)
		return err
	})
	return pair, err
}

// DisableMFA xoá secret TOTP và mã khôi phục của người gọi; route đòi xác thực lại có MFA trong 5 phút.
type DisableMFA struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
}

// NewDisableMFA ghép handler từ các port (gọi ở cmd/identity).
func NewDisableMFA(unitOfWork app.UnitOfWork, accounts app.AccountRepository) *DisableMFA {
	return &DisableMFA{unitOfWork: unitOfWork, accounts: accounts}
}

// Handle tắt MFA và ghi audit MfaDisabled. Lỗi domain.ErrUnauthenticated, domain.ErrMFANotEnrolled, domain.ErrMFARequiredForStaff.
func (handler *DisableMFA) Handle(ctx context.Context) error {
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, handler.accounts)
		if err != nil {
			return err
		}
		if err := account.DisableMFA(); err != nil {
			return err
		}
		return saveAccount(ctx, handler.accounts, account)
	})
}
