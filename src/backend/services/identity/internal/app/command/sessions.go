package command

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"sync"

	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// LoginFeatures là cờ tính năng đăng nhập; PhoneLogin mặc định tắt đến khi OPEN-07 được quyết định (spec §3.1).
type LoginFeatures struct {
	PhoneLogin bool
}

// Sessions gồm các lệnh phiên cho BFF (spec §3.2): đăng nhập mật khẩu, làm mới, đăng xuất.
type Sessions struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	throttles  app.LoginThrottleRepository
	tokens     app.RefreshTokenRepository
	hasher     app.PasswordHasher
	sessions   sessionIssuer
	features   LoginFeatures
	now        app.Clock

	// dummyHash là bản băm của chuỗi ngẫu nhiên, kiểm thay khi tài khoản không có/không có mật khẩu để thời gian phản hồi như nhau.
	dummyHashOnce sync.Once
	dummyHash     string
}

// NewSessions ghép nhóm lệnh từ các port (gọi ở cmd/identity).
func NewSessions(unitOfWork app.UnitOfWork, accounts app.AccountRepository, throttles app.LoginThrottleRepository,
	tokens app.RefreshTokenRepository, permissions app.PermissionReader, hasher app.PasswordHasher, issuer app.AccessTokenIssuer,
	features LoginFeatures, now app.Clock) *Sessions {
	return &Sessions{unitOfWork: unitOfWork, accounts: accounts, throttles: throttles, tokens: tokens, hasher: hasher,
		sessions: sessionIssuer{tokens: tokens, permissions: permissions, issuer: issuer, now: now}, features: features, now: now}
}

// LoginInput là định danh (email hoặc username, không phân biệt hoa thường), mật khẩu và IP người dùng cuối mà BFF thấy.
type LoginInput struct {
	Identifier, Password, IP string
}

// Validate kiểm IP (khoá bộ đếm theo IP). Định danh/mật khẩu cố ý không kiểm: sai dạng vẫn trả domain.ErrInvalidCredentials như
// sai giá trị để không lộ gì. Trả lỗi ValidationFailedCode.
func (input LoginInput) Validate() error {
	_, err := normalizedIP(input.IP)
	return err
}

// Login kiểm mật khẩu và mở phiên amr = [pwd]. Lỗi: domain.ErrInvalidCredentials (cùng lỗi dù tài khoản có hay không; bộ đếm và
// audit LoginFailed vẫn được lưu), domain.ErrLoginThrottled khi định danh hoặc IP đang bị khoá tạm, domain.ErrPhoneLoginDisabled
// khi định danh là số điện thoại và cờ tắt. Tài khoản không có hoặc không có mật khẩu vẫn chạy Verify với bản băm giả.
// Không log định danh, mật khẩu hay token.
// ponytail: khoá advisory theo IP giữ suốt lần Verify (~50 ms) nên đăng nhập cùng IP chạy tuần tự; tách khi có NAT lớn.
func (sessions *Sessions) Login(ctx context.Context, input LoginInput) (TokenPair, error) {
	if err := input.Validate(); err != nil {
		return TokenPair{}, err
	}
	ip, _ := normalizedIP(input.IP)
	login := domain.NormalizeLogin(input.Identifier)
	if !sessions.features.PhoneLogin && domain.IsPhoneLike(login) {
		return TokenPair{}, domain.ErrPhoneLoginDisabled
	}
	if tooLong(login, domain.IdentifierMaxLength) {
		login = "" // định danh quá dài không thể là tài khoản thật: đếm vào khoá rỗng, không băm chuỗi dài
	}
	var pair TokenPair
	err := runKeepingFailure(ctx, sessions.unitOfWork, func(ctx context.Context) (error, error) {
		now := sessions.now()
		accountThrottle, err := sessions.throttles.Lock(ctx, domain.AccountThrottleKey(login))
		if err != nil {
			return nil, err
		}
		ipThrottle, err := sessions.throttles.Lock(ctx, domain.IPThrottleKey(ip))
		if err != nil {
			return nil, err
		}
		if accountThrottle.IsLocked(now) || ipThrottle.IsLocked(now) {
			return domain.ErrLoginThrottled, nil
		}
		var account *domain.Account
		if login != "" {
			id, found, err := sessions.accounts.FindIDByLogin(ctx, login)
			if err != nil {
				return nil, err
			}
			if found {
				if account, _, err = sessions.accounts.GetForUpdate(ctx, id); err != nil {
					return nil, err
				}
			}
		}
		verification := sessions.verify(account, input.Password)
		if account == nil || account.PasswordHash() == "" || verification == app.PasswordFailed {
			if err := recordFailure(ctx, sessions.throttles, accountThrottle, domain.AccountThreshold, now); err != nil {
				return nil, err
			}
			if err := recordFailure(ctx, sessions.throttles, ipThrottle, domain.IPThreshold, now); err != nil {
				return nil, err
			}
			if account != nil {
				account.RecordLoginFailure()
				if err := writeEvents(ctx, account.PullEvents()); err != nil {
					return nil, err
				}
			}
			return domain.ErrInvalidCredentials, nil
		}
		// Bộ đếm IP giữ nguyên: đăng nhập đúng một tài khoản không xoá dấu dò tài khoản khác.
		if err := resetThrottle(ctx, sessions.throttles, accountThrottle); err != nil {
			return nil, err
		}
		if verification == app.PasswordRehashNeeded {
			hash, err := sessions.hasher.Hash(input.Password)
			if err != nil {
				return nil, err
			}
			account.Rehash(hash)
			if err := saveAccount(ctx, sessions.accounts, account); err != nil {
				return nil, err
			}
		}
		pair, err = sessions.sessions.open(ctx, account, []string{"pwd"})
		return nil, err
	})
	return pair, err
}

// verify so khớp mật khẩu với bản băm của account, hoặc bản băm giả khi không có (thời gian như nhau). Mật khẩu rỗng/quá dài bị
// từ chối không băm (chống DoS); điều kiện này không phụ thuộc tài khoản nên không lộ gì qua thời gian.
func (sessions *Sessions) verify(account *domain.Account, password string) app.PasswordVerification {
	if password == "" || tooLong(password, domain.PasswordMaxLength) {
		return app.PasswordFailed
	}
	sessions.dummyHashOnce.Do(func() {
		random := make([]byte, 24)
		_, _ = rand.Read(random)
		sessions.dummyHash, _ = sessions.hasher.Hash(base64.StdEncoding.EncodeToString(random))
	})
	hash := sessions.dummyHash
	if account != nil && account.PasswordHash() != "" {
		hash = account.PasswordHash()
	}
	return sessions.hasher.Verify(hash, password)
}

// Refresh đổi refreshToken lấy cặp token mới cùng phiên; token đã xoay bị đưa lại thì thu hồi cả phiên, ghi audit SessionRevoked
// (reuse) và vẫn lưu. Lỗi domain.ErrInvalidRefreshToken với mọi trường hợp không hợp lệ.
// Token nạp FOR UPDATE: hai request song song cùng token thì request sau thấy token đã dùng. Tài khoản cũng bị khoá dòng để
// access token mới đọc quyền sau khi lệnh đổi phân công (khoá cùng dòng) đã commit (finding 173.71).
func (sessions *Sessions) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	if !domain.ValidRefreshTokenInput(refreshToken) {
		return TokenPair{}, domain.ErrInvalidRefreshToken
	}
	var pair TokenPair
	err := runKeepingFailure(ctx, sessions.unitOfWork, func(ctx context.Context) (error, error) {
		now := sessions.now()
		current, found, err := sessions.tokens.GetForUpdate(ctx, domain.HashRefreshToken(refreshToken))
		if err != nil || !found {
			return domain.ErrInvalidRefreshToken, err
		}
		account, found, err := sessions.accounts.GetForUpdate(ctx, current.AccountID())
		if err != nil || !found {
			return domain.ErrInvalidRefreshToken, err
		}
		next, value, err := current.Rotate(account.Kind(), now)
		if errors.Is(err, domain.ErrRefreshTokenReused) {
			if err := sessions.tokens.RevokeFamily(ctx, current.FamilyID(), now); err != nil {
				return nil, err
			}
			account.RecordSessionRevoked(current.FamilyID(), "reuse")
			return domain.ErrInvalidRefreshToken, writeEvents(ctx, account.PullEvents())
		}
		if err != nil {
			return domain.ErrInvalidRefreshToken, nil
		}
		if err := sessions.tokens.MarkUsed(ctx, current); err != nil {
			return nil, err
		}
		if err := sessions.tokens.Add(ctx, next); err != nil {
			return nil, err
		}
		pair, err = sessions.sessions.pair(ctx, next, value, account)
		return nil, err
	})
	return pair, err
}

// Logout thu hồi cả phiên chứa refreshToken và ghi audit SessionRevoked (logout). Luôn thành công (không lộ token có tồn tại).
func (sessions *Sessions) Logout(ctx context.Context, refreshToken string) error {
	if !domain.ValidRefreshTokenInput(refreshToken) {
		return nil
	}
	return sessions.unitOfWork.Do(ctx, func(ctx context.Context) error {
		token, found, err := sessions.tokens.GetForUpdate(ctx, domain.HashRefreshToken(refreshToken))
		if err != nil || !found || token.Revoked() {
			return err
		}
		if err := sessions.tokens.RevokeFamily(ctx, token.FamilyID(), sessions.now()); err != nil {
			return err
		}
		account, found, err := sessions.accounts.GetForUpdate(ctx, token.AccountID())
		if err != nil || !found {
			return err
		}
		account.RecordSessionRevoked(token.FamilyID(), "logout")
		return writeEvents(ctx, account.PullEvents())
	})
}
