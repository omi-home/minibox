package command

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// MFA gồm các lệnh MFA TOTP của người đang đăng nhập (spec §3.5); tài khoản luôn lấy từ access token (sub), không từ body
// (finding 173.64).
type MFA struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	throttles  app.LoginThrottleRepository
	tokens     app.RefreshTokenRepository
	protector  app.SecretProtector
	sessions   sessionIssuer
	now        app.Clock
}

// NewMFA ghép nhóm lệnh từ các port (gọi ở cmd/identity).
func NewMFA(unitOfWork app.UnitOfWork, accounts app.AccountRepository, throttles app.LoginThrottleRepository, tokens app.RefreshTokenRepository,
	permissions app.PermissionReader, protector app.SecretProtector, issuer app.AccessTokenIssuer, now app.Clock) *MFA {
	return &MFA{unitOfWork: unitOfWork, accounts: accounts, throttles: throttles, tokens: tokens, protector: protector,
		sessions: sessionIssuer{tokens: tokens, permissions: permissions, issuer: issuer, now: now}, now: now}
}

// MFAEnrollment là secret TOTP vừa sinh (Base32 cho nhập tay) và URI otpauth để hiển thị QR; chỉ lộ một lần.
type MFAEnrollment struct {
	Secret, OtpauthURI string
}

// BeginEnrollment sinh secret mới (thay secret đang chờ nếu có), lưu bản mã hoá. Lỗi domain.ErrUnauthenticated,
// domain.ErrMFAAlreadyEnrolled.
func (mfa *MFA) BeginEnrollment(ctx context.Context) (MFAEnrollment, error) {
	var enrollment MFAEnrollment
	err := mfa.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, mfa.accounts)
		if err != nil {
			return err
		}
		secret := domain.NewTOTPSecret()
		encrypted, err := mfa.protector.Protect(account.ID(), secret)
		if err != nil {
			return err
		}
		if err := account.BeginMFAEnrollment(encrypted); err != nil {
			return err
		}
		if err := saveAccount(ctx, mfa.accounts, account); err != nil {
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

// checkCode chạy check (xác nhận hoặc kiểm mã) dưới bộ đếm MFA của tài khoản người gọi: đang khoá → domain.ErrMFAThrottled; sai
// → ghi một lần sai (vẫn lưu) và trả lỗi của check; đúng → xoá bộ đếm rồi chạy onSuccess. Secret hỏng (giải mã lỗi) được log
// và tính như sai mã, không trả 500 (finding 173.61).
func (mfa *MFA) checkCode(ctx context.Context, requireConfirmed bool,
	check func(account *domain.Account, secret []byte) error,
	onSuccess func(ctx context.Context, account *domain.Account) error) error {
	return runKeepingFailure(ctx, mfa.unitOfWork, func(ctx context.Context) (error, error) {
		accountID, _, err := callerAccountID(ctx)
		if err != nil {
			return err, nil
		}
		now := mfa.now()
		throttle, err := mfa.throttles.Lock(ctx, domain.MFAThrottleKey(accountID))
		if err != nil {
			return nil, err
		}
		if throttle.IsLocked(now) {
			return domain.ErrMFAThrottled, nil
		}
		account, found, err := mfa.accounts.GetForUpdate(ctx, accountID)
		if err != nil {
			return nil, err
		}
		if !found || (requireConfirmed && !account.HasMFA()) || (!requireConfirmed && !account.HasPendingMFA()) {
			return domain.ErrMFANotEnrolled, nil
		}
		secret, err := mfa.protector.Unprotect(accountID, account.MFASecretEncrypted())
		var checkErr error = domain.ErrInvalidMFACode
		if err != nil {
			slog.ErrorContext(ctx, "identity: secret MFA hỏng, không giải mã được", "account_id", accountID, "error", err)
		} else {
			checkErr = check(account, secret)
		}
		if checkErr != nil {
			return checkErr, recordFailure(ctx, mfa.throttles, throttle, domain.AccountThreshold, now)
		}
		if err := resetThrottle(ctx, mfa.throttles, throttle); err != nil {
			return nil, err
		}
		return nil, onSuccess(ctx, account)
	})
}

// ConfirmEnrollment bật MFA khi code khớp secret đang chờ, trả bộ mã khôi phục mới (chỉ lộ một lần) và ghi audit MfaEnabled.
// Lỗi domain.ErrUnauthenticated, domain.ErrMFANotEnrolled, domain.ErrInvalidMFACode, domain.ErrMFAThrottled.
func (mfa *MFA) ConfirmEnrollment(ctx context.Context, code string) ([]string, error) {
	if err := validMFACode(code); err != nil {
		return nil, err
	}
	var codes []string
	err := mfa.checkCode(ctx, false, func(account *domain.Account, secret []byte) error {
		var err error
		codes, err = account.ConfirmMFA(secret, code, mfa.now())
		return err
	}, func(ctx context.Context, account *domain.Account) error {
		return saveAccount(ctx, mfa.accounts, account)
	})
	return codes, err
}

// VerifyInput là mã TOTP 6 chữ số hoặc mã khôi phục, và refresh token của phiên hiện tại (tuỳ chọn) để thu hồi khi đạt.
type VerifyInput struct {
	Code, RefreshToken string
}

// Verify kiểm yếu tố thứ hai (sau mật khẩu/đăng nhập xã hội) hoặc xác thực lại (step-up) và mở phiên mới với amr của phiên hiện
// tại thêm "mfa", auth_time = bây giờ. Refresh token cũ chỉ bị thu hồi khi thuộc chính tài khoản người gọi (finding 173.170).
// Lỗi domain.ErrUnauthenticated, domain.ErrMFANotEnrolled, domain.ErrInvalidMFACode, domain.ErrMFAThrottled.
func (mfa *MFA) Verify(ctx context.Context, input VerifyInput) (TokenPair, error) {
	if err := validMFACode(input.Code); err != nil {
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
	var pair TokenPair
	err = mfa.checkCode(ctx, true, func(account *domain.Account, secret []byte) error {
		return account.VerifyMFA(secret, input.Code, mfa.now())
	}, func(ctx context.Context, account *domain.Account) error {
		if domain.ValidRefreshTokenInput(input.RefreshToken) {
			previous, found, err := mfa.tokens.GetForUpdate(ctx, domain.HashRefreshToken(input.RefreshToken))
			if err != nil {
				return err
			}
			if found && !previous.Revoked() && previous.AccountID() == account.ID() {
				if err := mfa.tokens.RevokeFamily(ctx, previous.FamilyID(), mfa.now()); err != nil {
					return err
				}
				account.RecordSessionRevoked(previous.FamilyID(), "mfa")
			}
		}
		if err := saveAccount(ctx, mfa.accounts, account); err != nil {
			return err
		}
		var err error
		pair, err = mfa.sessions.open(ctx, account, authMethods)
		return err
	})
	return pair, err
}

// Disable xoá secret TOTP và mã khôi phục của người gọi, ghi audit MfaDisabled; route đòi xác thực lại có MFA trong 5 phút.
// Lỗi domain.ErrUnauthenticated, domain.ErrMFANotEnrolled, domain.ErrMFARequiredForStaff.
func (mfa *MFA) Disable(ctx context.Context) error {
	return mfa.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, mfa.accounts)
		if err != nil {
			return err
		}
		if err := account.DisableMFA(); err != nil {
			return err
		}
		return saveAccount(ctx, mfa.accounts, account)
	})
}
