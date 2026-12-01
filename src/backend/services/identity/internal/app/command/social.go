package command

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"minibox/pkg/currentuser"
	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// ReauthenticationMaxAge là tuổi tối đa của auth_time cho thao tác đổi cách đăng nhập (như step-up của endpoint nhạy cảm).
const ReauthenticationMaxAge = 5 * time.Minute

// reauthenticationClockSkew là độ lệch đồng hồ chấp nhận cho auth_time ở tương lai.
const reauthenticationClockSkew = time.Minute

// codeVerifierPattern là dạng PKCE code verifier theo RFC 7636.
var codeVerifierPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

// Social gồm các lệnh đăng nhập Google/Facebook và liên kết danh tính (spec §3.3): không tự gộp tài khoản theo email.
type Social struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	tokens     app.RefreshTokenRepository
	providers  map[string]app.ExternalIdentityProvider
	mail       app.EmailSender
	events     app.EventPublisher
	sessions   sessionIssuer
	now        app.Clock
}

// NewSocial ghép nhóm lệnh từ các port (gọi ở cmd/identity); providers là các provider đang bật.
func NewSocial(unitOfWork app.UnitOfWork, accounts app.AccountRepository, tokens app.RefreshTokenRepository, permissions app.PermissionReader,
	issuer app.AccessTokenIssuer, providers []app.ExternalIdentityProvider, mail app.EmailSender, events app.EventPublisher, now app.Clock) *Social {
	byName := make(map[string]app.ExternalIdentityProvider, len(providers))
	for _, provider := range providers {
		byName[provider.Name()] = provider
	}
	return &Social{unitOfWork: unitOfWork, accounts: accounts, tokens: tokens, providers: byName, mail: mail, events: events,
		sessions: sessionIssuer{tokens: tokens, permissions: permissions, issuer: issuer, now: now}, now: now}
}

// SocialLoginInput là kết quả OAuth2 authorization code + PKCE BFF đã chạy với provider.
type SocialLoginInput struct {
	Provider, Code, CodeVerifier, RedirectURI string
}

// Validate kiểm code 1–2048 ký tự, verifier đúng RFC 7636, redirect URI tuyệt đối http(s) tối đa 2048 ký tự.
func (input SocialLoginInput) Validate() error {
	if input.Code == "" || tooLong(input.Code, 2048) || !codeVerifierPattern.MatchString(input.CodeVerifier) {
		return invalid("Code hoặc code verifier không hợp lệ.")
	}
	redirect, err := url.Parse(input.RedirectURI)
	if err != nil || tooLong(input.RedirectURI, 2048) || !redirect.IsAbs() || redirect.Host == "" || (redirect.Scheme != "https" && redirect.Scheme != "http") {
		return invalid("Redirect URI không hợp lệ.")
	}
	return nil
}

// Login đổi code lấy danh tính rồi mở phiên amr = [<provider>]: danh tính đã liên kết → tài khoản đó; email mới → tạo tài khoản
// khách (phát AccountRegistered); email đã có tài khoản → không gộp, ghi yêu cầu liên kết chờ xác minh và trả
// domain.SocialEmailTaken (link token ở Details[0], vẫn lưu). Lỗi khác: domain.ErrSocialProviderUnavailable,
// domain.ErrSocialLoginFailed, domain.ErrSocialEmailUnverified. Không đếm sai theo IP: code do provider cấp một lần.
func (social *Social) Login(ctx context.Context, input SocialLoginInput) (TokenPair, error) {
	provider, enabled := social.providers[input.Provider]
	if !enabled {
		return TokenPair{}, domain.ErrSocialProviderUnavailable
	}
	if err := input.Validate(); err != nil {
		return TokenPair{}, err
	}
	identity, ok := provider.Exchange(ctx, input.Code, input.CodeVerifier, input.RedirectURI)
	if !ok || identity.Subject == "" || tooLong(identity.Subject, 255) {
		return TokenPair{}, domain.ErrSocialLoginFailed
	}
	var pair TokenPair
	err := runKeepingFailure(ctx, social.unitOfWork, func(ctx context.Context) (error, error) {
		now := social.now()
		linkedID, linked, err := social.accounts.FindIDByExternalLogin(ctx, provider.Name(), identity.Subject)
		if err != nil {
			return nil, err
		}
		if linked {
			account, found, err := social.accounts.GetForUpdate(ctx, linkedID)
			if err != nil || !found {
				return domain.ErrSocialLoginFailed, err
			}
			pair, err = social.sessions.open(ctx, account, []string{provider.Name()})
			return nil, err
		}
		if identity.Email == "" || !identity.EmailVerified {
			return domain.ErrSocialEmailUnverified, nil
		}
		existingID, exists, err := social.accounts.FindIDByLogin(ctx, domain.NormalizeLogin(identity.Email))
		if err != nil {
			return nil, err
		}
		if exists {
			account, found, err := social.accounts.GetForUpdate(ctx, existingID)
			if err != nil || !found {
				return domain.ErrSocialLoginFailed, err
			}
			token, err := account.RequestExternalLink(provider.Name(), identity.Subject, now)
			if err != nil {
				return nil, err
			}
			return domain.SocialEmailTaken(token), saveAccount(ctx, social.accounts, account)
		}
		id, err := newID()
		if err != nil {
			return nil, err
		}
		account, err := domain.RegisterExternalAccount(id, provider.Name(), identity.Subject, identity.Email, now)
		if err != nil {
			return err, nil
		}
		if err := addAccount(ctx, social.accounts, social.events, account); err != nil {
			return nil, err
		}
		pair, err = social.sessions.open(ctx, account, []string{provider.Name()})
		return nil, err
	})
	return pair, err
}

// validLinkToken kiểm link token (base64url 256 bit) trước khi băm/tra DB, trả bản đã bỏ khoảng trắng.
func validLinkToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" || tooLong(token, tokenMaxLength) {
		return "", invalid("Link token không hợp lệ.")
	}
	return token, nil
}

// lockByLinkToken khoá tài khoản có yêu cầu liên kết khớp token; không có → domain.ErrInvalidSocialLink (failure).
func (social *Social) lockByLinkToken(ctx context.Context, token string) (*domain.Account, error, error) {
	id, found, err := social.accounts.FindIDByExternalLinkToken(ctx, domain.HashToken(token))
	if err != nil || !found {
		return nil, domain.ErrInvalidSocialLink, err
	}
	account, found, err := social.accounts.GetForUpdate(ctx, id)
	if err != nil || !found {
		return nil, domain.ErrInvalidSocialLink, err
	}
	return account, nil, nil
}

// RequestLinkCode cấp mã liên kết mới và gửi tới email của tài khoản có sẵn (không phải email người dùng nhập). Lỗi
// domain.ErrInvalidSocialLink, domain.ErrSocialLinkCodeThrottled. Ghi mã trước rồi mới gửi; lỗi gửi làm lệnh rollback.
func (social *Social) RequestLinkCode(ctx context.Context, linkToken string) error {
	token, err := validLinkToken(linkToken)
	if err != nil {
		return err
	}
	return social.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, failure, err := social.lockByLinkToken(ctx, token)
		if err != nil {
			return err
		}
		if failure != nil {
			return failure
		}
		code, err := account.IssueExternalLinkCode(token, social.now())
		if err != nil {
			return err
		}
		providerName := "Facebook"
		if account.ExternalLinkProvider() == "google" {
			providerName = "Google"
		}
		if err := saveAccount(ctx, social.accounts, account); err != nil {
			return err
		}
		return social.mail.Send(ctx, app.EmailMessage{To: account.Email(), Subject: "Mã liên kết Minibox: " + code,
			Body: fmt.Sprintf("Có người muốn liên kết tài khoản %s với tài khoản Minibox của bạn.\n\nMã xác minh: %s\n\n"+
				"Mã hết hạn sau %d phút. Nếu không phải bạn, hãy bỏ qua email này: tài khoản của bạn không thay đổi.\n",
				providerName, code, int(domain.ExternalLinkLifetime.Minutes()))})
	})
}

// VerifyLinkInput là link token và mã 6 chữ số trong email.
type VerifyLinkInput struct {
	LinkToken, Code string
}

// VerifyLink liên kết bằng mã email rồi mở phiên của tài khoản có sẵn với amr = [<provider>] (MFARequired khi tài khoản đã bật
// MFA). Tài khoản chưa xác minh bị đặt lại (mất mật khẩu đặt trước) thì mọi phiên cũ bị thu hồi. Lỗi domain.ErrInvalidSocialLink
// (sai mã vẫn lưu bộ đếm).
func (social *Social) VerifyLink(ctx context.Context, input VerifyLinkInput) (TokenPair, error) {
	token, err := validLinkToken(input.LinkToken)
	if err != nil {
		return TokenPair{}, err
	}
	code := strings.TrimSpace(input.Code)
	if code == "" || tooLong(code, codeMaxLength) {
		return TokenPair{}, invalid("Mã không hợp lệ.")
	}
	var pair TokenPair
	err = runKeepingFailure(ctx, social.unitOfWork, func(ctx context.Context) (error, error) {
		account, failure, err := social.lockByLinkToken(ctx, token)
		if err != nil || failure != nil {
			return failure, err
		}
		now := social.now()
		unverified := !account.EmailVerified()
		provider, linkErr := account.ConfirmExternalLinkByCode(token, code, now)
		if err := saveAccount(ctx, social.accounts, account); err != nil {
			return nil, err
		}
		if linkErr != nil {
			return linkErr, nil
		}
		if unverified {
			if err := social.tokens.RevokeAccount(ctx, account.ID(), now); err != nil {
				return nil, err
			}
		}
		pair, err = social.sessions.open(ctx, account, []string{provider})
		return nil, err
	})
	return pair, err
}

// checkReauthentication kiểm phiên người gọi xác thực trong ReauthenticationMaxAge (không ở tương lai quá 1 phút) và có mfa nếu
// tài khoản đã bật MFA; khách chưa bật MFA xác thực lại bằng mật khẩu hoặc Google/Facebook cũng đạt.
// Trả domain.ErrReauthenticationRequired.
func checkReauthentication(user currentuser.User, account *domain.Account, now time.Time) error {
	authenticatedAt := user.AuthenticatedAt
	if authenticatedAt.IsZero() || authenticatedAt.After(now.Add(reauthenticationClockSkew)) || now.Sub(authenticatedAt) > ReauthenticationMaxAge ||
		(account.HasMFA() && !user.HasMFA()) {
		return domain.ErrReauthenticationRequired
	}
	return nil
}

// Link liên kết danh tính đang chờ vào tài khoản của người gọi khi yêu cầu thuộc đúng tài khoản đó, sau khi kiểm xác thực lại.
// Lỗi domain.ErrUnauthenticated, domain.ErrReauthenticationRequired, domain.ErrInvalidSocialLink (token sai, hết hạn, của tài
// khoản khác).
func (social *Social) Link(ctx context.Context, linkToken string) error {
	token, err := validLinkToken(linkToken)
	if err != nil {
		return err
	}
	return social.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, user, err := lockCallerAccount(ctx, social.accounts)
		if err != nil {
			return err
		}
		now := social.now()
		if err := checkReauthentication(user, account, now); err != nil {
			return err
		}
		if _, err := account.ConfirmExternalLink(token, now); err != nil {
			return err
		}
		return saveAccount(ctx, social.accounts, account)
	})
}

// Unlink gỡ danh tính provider khỏi tài khoản của người gọi sau khi kiểm xác thực lại. Lỗi domain.ErrUnauthenticated,
// domain.ErrReauthenticationRequired, domain.ErrExternalLoginNotFound, domain.ErrLastLoginMethod.
func (social *Social) Unlink(ctx context.Context, provider string) error {
	if provider == "" || tooLong(provider, providerMaxLength) {
		return invalid("Provider không hợp lệ.")
	}
	return social.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, user, err := lockCallerAccount(ctx, social.accounts)
		if err != nil {
			return err
		}
		if err := checkReauthentication(user, account, social.now()); err != nil {
			return err
		}
		if err := account.UnlinkExternal(provider); err != nil {
			return err
		}
		return saveAccount(ctx, social.accounts, account)
	})
}
