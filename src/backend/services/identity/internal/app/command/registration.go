package command

import (
	"context"
	"fmt"
	"strings"

	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// Lệnh tài khoản khách không cần đăng nhập (spec §3.1, §3.4): đăng ký, xác minh email, gửi lại mã, quên và đặt lại mật khẩu.
// Các lệnh trả thành công cả khi tài khoản không tồn tại (không lộ tài khoản), có giới hạn theo IP và email.

// RegisterInput là dữ liệu khách tự đăng ký; cần ít nhất một trong Email/Username. IP là IP người dùng do BFF chuyển tiếp.
type RegisterInput struct {
	Email, Username, Password, IP string
}

// Validate kiểm hình thức: IP hợp lệ, email/username không quá dài. Trả lỗi ValidationFailedCode.
func (input RegisterInput) Validate() error {
	if _, err := normalizedIP(input.IP); err != nil {
		return err
	}
	if tooLong(input.Email, domain.IdentifierMaxLength) || tooLong(input.Username, domain.IdentifierMaxLength) {
		return invalid("Email hoặc username quá dài.")
	}
	return nil
}

// Register tạo tài khoản customer chưa xác minh và gửi mã/link xác minh email.
type Register struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	throttles  app.LoginThrottleRepository
	hasher     app.PasswordHasher
	mail       app.EmailSender
	links      app.EmailLinks
	events     app.EventPublisher
	now        app.Clock
}

// NewRegister ghép handler từ các port (gọi ở cmd/identity).
func NewRegister(unitOfWork app.UnitOfWork, accounts app.AccountRepository, throttles app.LoginThrottleRepository, hasher app.PasswordHasher,
	mail app.EmailSender, links app.EmailLinks, events app.EventPublisher, now app.Clock) *Register {
	return &Register{unitOfWork: unitOfWork, accounts: accounts, throttles: throttles, hasher: hasher, mail: mail, links: links, events: events, now: now}
}

// Handle tạo tài khoản, phát identity.AccountRegistered.v1, ghi audit và gửi mã/link xác minh tới email (nếu có). Thành công cả
// khi email/username đã có (không tạo, không đổi gì). Lỗi: lỗi mật khẩu/định danh của domain, domain.ErrRegisterThrottled khi IP
// đăng ký quá domain.RegisterIPThreshold lần trong cửa sổ. Hai lệnh song song cùng email vỡ UNIQUE ở DB (500), không tạo trùng.
// Lỗi gửi email làm lệnh rollback.
func (handler *Register) Handle(ctx context.Context, input RegisterInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	ip, _ := normalizedIP(input.IP)
	if err := domain.ValidatePassword(input.Password); err != nil {
		return err
	}
	id, err := newID()
	if err != nil {
		return err
	}
	account, err := domain.RegisterAccount(id, domain.KindCustomer, input.Email, input.Username, "")
	if err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		now := handler.now()
		throttle, err := handler.throttles.Lock(ctx, domain.RegisterThrottleKey(ip))
		if err != nil {
			return err
		}
		if throttle.IsLocked(now) {
			return domain.ErrRegisterThrottled
		}
		if err := recordFailure(ctx, handler.throttles, throttle, domain.RegisterIPThreshold, now); err != nil {
			return err
		}
		// Băm trước khi tra trùng: thời gian phản hồi như nhau dù tài khoản đã có.
		hash, err := handler.hasher.Hash(input.Password)
		if err != nil {
			return err
		}
		account.Rehash(hash)
		state := account.State()
		for _, login := range []string{state.Email, state.Username} {
			if login == "" {
				continue
			}
			if _, taken, err := handler.accounts.FindIDByLogin(ctx, login); err != nil || taken {
				return err
			}
		}
		secret, verificationErr := account.IssueEmailVerification(now)
		if err := addAccount(ctx, handler.accounts, handler.events, account); err != nil {
			return err
		}
		if verificationErr != nil { // không có email: không gửi gì
			return nil
		}
		return sendVerification(ctx, handler.mail, handler.links, account.Email(), secret)
	})
}

// sendVerification gửi email chứa mã 6 chữ số và link xác minh.
func sendVerification(ctx context.Context, mail app.EmailSender, links app.EmailLinks, email string, secret domain.EmailVerificationSecret) error {
	return mail.Send(ctx, app.EmailMessage{To: email, Subject: "Mã xác minh Minibox: " + secret.Code,
		Body: fmt.Sprintf("Mã xác minh email của bạn: %s\n\nHoặc mở link: %s?token=%s\n\nMã và link hết hạn sau %d phút. "+
			"Nếu bạn không đăng ký Minibox, hãy bỏ qua email này.\n",
			secret.Code, links.VerifyEmailURL, secret.Token, int(domain.EmailVerificationLifetime.Minutes()))})
}

// VerifyEmailInput là token của link, hoặc Email kèm Code 6 chữ số.
type VerifyEmailInput struct {
	Email, Code, Token string
}

// Validate kiểm có token, hoặc có cả email lẫn mã; chặn chuỗi quá dài. Trả lỗi ValidationFailedCode.
func (input VerifyEmailInput) Validate() error {
	if tooLong(input.Token, tokenMaxLength) || tooLong(input.Email, domain.IdentifierMaxLength) || tooLong(input.Code, codeMaxLength) {
		return invalid("Token, email hoặc mã quá dài.")
	}
	if strings.TrimSpace(input.Token) == "" && (strings.TrimSpace(input.Email) == "" || strings.TrimSpace(input.Code) == "") {
		return invalid("Cần token của link, hoặc email kèm mã.")
	}
	return nil
}

// VerifyEmail đặt email đã xác minh khi mã/link đúng và còn hạn.
type VerifyEmail struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	now        app.Clock
}

// NewVerifyEmail ghép handler từ các port (gọi ở cmd/identity).
func NewVerifyEmail(unitOfWork app.UnitOfWork, accounts app.AccountRepository, now app.Clock) *VerifyEmail {
	return &VerifyEmail{unitOfWork: unitOfWork, accounts: accounts, now: now}
}

// Handle xác minh email (thành công cả khi đã xác minh từ trước), ghi audit EmailVerified. Lỗi domain.ErrInvalidEmailVerification
// khi sai, hết hạn, không có mã chờ hoặc không có tài khoản (không lộ tài khoản tồn tại). Khoá dòng tài khoản để lần nhập song
// song đếm sai tuần tự; sai vẫn lưu bộ đếm.
func (handler *VerifyEmail) Handle(ctx context.Context, input VerifyEmailInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	token := strings.TrimSpace(input.Token)
	email := domain.NormalizeLogin(input.Email)
	return runKeepingFailure(ctx, handler.unitOfWork, func(ctx context.Context) (error, error) {
		var id string
		var found bool
		var err error
		if token != "" {
			id, found, err = handler.accounts.FindIDByEmailVerificationToken(ctx, domain.HashToken(token))
		} else {
			id, found, err = handler.accounts.FindIDByLogin(ctx, email)
		}
		if err != nil || !found {
			return domain.ErrInvalidEmailVerification, err
		}
		account, found, err := handler.accounts.GetForUpdate(ctx, id)
		if err != nil || !found {
			return domain.ErrInvalidEmailVerification, err
		}
		if token == "" && account.Email() != email { // email trùng username của người khác
			return domain.ErrInvalidEmailVerification, nil
		}
		verified := account.VerifyEmail(strings.TrimSpace(input.Code), token, handler.now())
		return verified, saveAccount(ctx, handler.accounts, account)
	})
}

// EmailRequestInput là email đã đăng ký và IP người gọi (gửi lại mã xác minh, quên mật khẩu).
type EmailRequestInput struct {
	Email, IP string
}

// Validate kiểm email không rỗng/không quá dài và IP hợp lệ. Trả lỗi ValidationFailedCode.
func (input EmailRequestInput) Validate() error {
	if err := validEmailInput(input.Email); err != nil {
		return err
	}
	_, err := normalizedIP(input.IP)
	return err
}

// lockEmailAndIP khoá bộ đếm theo email (trước) và IP (sau, như đăng nhập để không deadlock); đang khoá thì trả throttled,
// không thì ghi một lượt vào cả hai.
func lockEmailAndIP(ctx context.Context, throttles app.LoginThrottleRepository, now app.Clock, emailKey, ip string, throttled error) error {
	moment := now()
	emailThrottle, err := throttles.Lock(ctx, emailKey)
	if err != nil {
		return err
	}
	ipThrottle, err := throttles.Lock(ctx, domain.RegisterThrottleKey(ip))
	if err != nil {
		return err
	}
	if emailThrottle.IsLocked(moment) || ipThrottle.IsLocked(moment) {
		return throttled
	}
	if err := recordFailure(ctx, throttles, emailThrottle, domain.EmailThreshold, moment); err != nil {
		return err
	}
	return recordFailure(ctx, throttles, ipThrottle, domain.RegisterIPThreshold, moment)
}

// lockAccountByEmail khoá tài khoản có email đúng bằng email (không khớp username của người khác); found = false nếu không có.
func lockAccountByEmail(ctx context.Context, accounts app.AccountRepository, email string) (*domain.Account, bool, error) {
	id, found, err := accounts.FindIDByLogin(ctx, email)
	if err != nil || !found {
		return nil, false, err
	}
	account, found, err := accounts.GetForUpdate(ctx, id)
	if err != nil || !found || account.Email() != email {
		return nil, false, err
	}
	return account, true, nil
}

// ResendEmailVerification cấp lại và gửi mã/link xác minh (cặp mới thay cặp cũ).
type ResendEmailVerification struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	throttles  app.LoginThrottleRepository
	mail       app.EmailSender
	links      app.EmailLinks
	now        app.Clock
}

// NewResendEmailVerification ghép handler từ các port (gọi ở cmd/identity).
func NewResendEmailVerification(unitOfWork app.UnitOfWork, accounts app.AccountRepository, throttles app.LoginThrottleRepository,
	mail app.EmailSender, links app.EmailLinks, now app.Clock) *ResendEmailVerification {
	return &ResendEmailVerification{unitOfWork: unitOfWork, accounts: accounts, throttles: throttles, mail: mail, links: links, now: now}
}

// Handle gửi lại mã; thành công cả khi email không có tài khoản hoặc đã xác minh (không gửi gì). Lỗi
// domain.ErrEmailVerificationThrottled khi email hoặc IP đang bị khoá tạm.
func (handler *ResendEmailVerification) Handle(ctx context.Context, input EmailRequestInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	ip, _ := normalizedIP(input.IP)
	email := domain.NormalizeLogin(input.Email)
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := lockEmailAndIP(ctx, handler.throttles, handler.now, domain.VerifyEmailThrottleKey(email), ip, domain.ErrEmailVerificationThrottled); err != nil {
			return err
		}
		account, found, err := lockAccountByEmail(ctx, handler.accounts, email)
		if err != nil || !found {
			return err
		}
		secret, err := account.IssueEmailVerification(handler.now())
		if err != nil {
			return nil // đã xác minh: không gửi gì, không lộ
		}
		if err := saveAccount(ctx, handler.accounts, account); err != nil {
			return err
		}
		return sendVerification(ctx, handler.mail, handler.links, email, secret)
	})
}

// ForgotPassword cấp và gửi link đặt lại mật khẩu (link mới thay link cũ).
type ForgotPassword struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	throttles  app.LoginThrottleRepository
	mail       app.EmailSender
	links      app.EmailLinks
	now        app.Clock
}

// NewForgotPassword ghép handler từ các port (gọi ở cmd/identity).
func NewForgotPassword(unitOfWork app.UnitOfWork, accounts app.AccountRepository, throttles app.LoginThrottleRepository,
	mail app.EmailSender, links app.EmailLinks, now app.Clock) *ForgotPassword {
	return &ForgotPassword{unitOfWork: unitOfWork, accounts: accounts, throttles: throttles, mail: mail, links: links, now: now}
}

// Handle gửi link; thành công cả khi email không có tài khoản. Lỗi domain.ErrPasswordResetThrottled khi email hoặc IP đang bị
// khoá tạm. Email gửi trước commit: lỗi gửi làm lệnh rollback.
func (handler *ForgotPassword) Handle(ctx context.Context, input EmailRequestInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	ip, _ := normalizedIP(input.IP)
	email := domain.NormalizeLogin(input.Email)
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := lockEmailAndIP(ctx, handler.throttles, handler.now, domain.PasswordResetThrottleKey(email), ip, domain.ErrPasswordResetThrottled); err != nil {
			return err
		}
		account, found, err := lockAccountByEmail(ctx, handler.accounts, email)
		if err != nil || !found {
			return err
		}
		secret, issued := account.IssuePasswordReset(handler.now())
		if !issued {
			return nil
		}
		if err := saveAccount(ctx, handler.accounts, account); err != nil {
			return err
		}
		return handler.mail.Send(ctx, app.EmailMessage{To: email, Subject: "Đặt lại mật khẩu Minibox",
			Body: fmt.Sprintf("Mở link để đặt lại mật khẩu: %s?token=%s\n\nLink dùng được một lần và hết hạn sau %d phút. "+
				"Đặt lại mật khẩu sẽ đăng xuất mọi thiết bị.\nNếu bạn không yêu cầu, hãy bỏ qua email này: mật khẩu hiện tại vẫn giữ nguyên.\n",
				handler.links.ResetPasswordURL, secret.Token, int(domain.PasswordResetLifetime.Minutes()))})
	})
}

// ResetPasswordInput là token của link đặt lại và mật khẩu mới.
type ResetPasswordInput struct {
	Token, Password string
}

// Validate kiểm có token và không quá dài (chặn trước khi băm/tra DB). Trả lỗi ValidationFailedCode.
func (input ResetPasswordInput) Validate() error {
	if strings.TrimSpace(input.Token) == "" || tooLong(input.Token, tokenMaxLength) {
		return invalid("Token không hợp lệ.")
	}
	return nil
}

// ResetPassword đặt mật khẩu mới bằng link đặt lại (dùng một lần).
type ResetPassword struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	tokens     app.RefreshTokenRepository
	hasher     app.PasswordHasher
	now        app.Clock
}

// NewResetPassword ghép handler từ các port (gọi ở cmd/identity).
func NewResetPassword(unitOfWork app.UnitOfWork, accounts app.AccountRepository, tokens app.RefreshTokenRepository, hasher app.PasswordHasher,
	now app.Clock) *ResetPassword {
	return &ResetPassword{unitOfWork: unitOfWork, accounts: accounts, tokens: tokens, hasher: hasher, now: now}
}

// Handle thay mật khẩu, xoá link, thu hồi mọi refresh token của tài khoản và ghi audit PasswordResetCompleted. Lỗi: lỗi mật khẩu
// yếu của domain (link vẫn dùng được); domain.ErrInvalidPasswordReset khi link sai, hết hạn, đã dùng hoặc không có tài khoản.
// Khoá dòng tài khoản: hai lệnh song song cùng link chỉ một lệnh thành công.
func (handler *ResetPassword) Handle(ctx context.Context, input ResetPasswordInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := domain.ValidatePassword(input.Password); err != nil {
		return err
	}
	token := strings.TrimSpace(input.Token)
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		id, found, err := handler.accounts.FindIDByPasswordResetToken(ctx, domain.HashToken(token))
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrInvalidPasswordReset
		}
		account, found, err := handler.accounts.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrInvalidPasswordReset
		}
		hash, err := handler.hasher.Hash(input.Password)
		if err != nil {
			return err
		}
		now := handler.now()
		if err := account.ResetPassword(token, hash, now); err != nil {
			return err
		}
		if err := saveAccount(ctx, handler.accounts, account); err != nil {
			return err
		}
		return handler.tokens.RevokeAccount(ctx, account.ID(), now)
	})
}
