// Package command chứa các lệnh đổi trạng thái của service identity: mỗi lệnh một handler (input + Validate() nếu cần +
// Handle), file gom theo tính năng (đăng ký, phiên, MFA, đăng nhập xã hội, phân công, tùy chọn).
// Handle: Validate → UnitOfWork.Do(tải/khoá aggregate → authz.Ensure với dữ liệu đã tải nếu cần → method domain → lưu + outbox +
// audit). Lỗi nghiệp vụ cần lưu cả khi trả lỗi (đếm sai) đi qua runKeepingFailure. File này chứa phần dùng chung.
package command

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"minibox/pkg/audit"
	"minibox/pkg/currentuser"
	"minibox/services/identity/contracts"
	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// TokenPair là cặp token trả cho BFF (trình duyệt không bao giờ nhận).
type TokenPair struct {
	AccessToken           string
	AccessTokenExpiresAt  time.Time
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
	// AuthMethods là phương thức đã xác thực của phiên ("pwd", "mfa", "google"…).
	AuthMethods []string
	// MFARequired: phiên chưa có mfa mà tài khoản cần MFA (nhân viên, hoặc khách đã bật): BFF chỉ cho tới màn hình nhập mã hoặc
	// đăng ký MFA, không coi là đã đăng nhập.
	MFARequired bool
}

// sessionIssuer mở phiên (refresh token) và ký access token với quyền hiện hành, trong transaction của lệnh đang chạy.
type sessionIssuer struct {
	tokens      app.RefreshTokenRepository
	permissions app.PermissionReader
	issuer      app.AccessTokenIssuer
	now         app.Clock
}

// open mở phiên mới cho account đã xác thực bằng authMethods.
func (sessions sessionIssuer) open(ctx context.Context, account *domain.Account, authMethods []string) (TokenPair, error) {
	familyID, err := uuid.NewV7()
	if err != nil {
		return TokenPair{}, fmt.Errorf("command: sinh id phiên: %w", err)
	}
	token, value := domain.OpenSession(familyID.String(), account.ID(), account.Kind(), authMethods, sessions.now())
	if err := sessions.tokens.Add(ctx, token); err != nil {
		return TokenPair{}, err
	}
	return sessions.pair(ctx, token, value, account)
}

// pair ký access token cho refresh token vừa mở hoặc vừa xoay.
func (sessions sessionIssuer) pair(ctx context.Context, token *domain.RefreshToken, value string, account *domain.Account) (TokenPair, error) {
	permissions, err := sessions.permissions.ForAccount(ctx, token.AccountID())
	if err != nil {
		return TokenPair{}, err
	}
	authMethods := token.AuthMethods()
	accessToken, expiresAt, err := sessions.issuer.Issue(app.AccessTokenClaims{Subject: token.AccountID(), Kind: string(account.Kind()),
		Permissions: permissions, AuthenticatedAt: token.AuthTime(), AuthenticationMethods: authMethods})
	if err != nil {
		return TokenPair{}, err
	}
	// ponytail: khách đã bật MFA mà phiên chỉ pwd chỉ bị chặn ở BFF (token không rời BFF); thêm claim nếu có client khác BFF.
	mfaRequired := (account.Kind() == domain.KindStaff || account.HasMFA()) && !slices.Contains(authMethods, "mfa")
	return TokenPair{AccessToken: accessToken, AccessTokenExpiresAt: expiresAt, RefreshToken: value, RefreshTokenExpiresAt: token.ExpiresAt(),
		AuthMethods: authMethods, MFARequired: mfaRequired}, nil
}

// runKeepingFailure chạy work trong một transaction. work trả (failure, err): err khác nil thì rollback và trả err; failure khác
// nil (lỗi nghiệp vụ như sai mật khẩu, sai mã) thì vẫn commit — bộ đếm sai và audit được lưu — rồi trả failure.
func runKeepingFailure(ctx context.Context, unitOfWork app.UnitOfWork, work func(ctx context.Context) (failure, err error)) error {
	var failure error
	if err := unitOfWork.Do(ctx, func(ctx context.Context) error {
		var err error
		failure, err = work(ctx)
		return err
	}); err != nil {
		return err
	}
	return failure
}

// saveAccount lưu tài khoản đã tải rồi ghi audit cho mọi event của nó (cùng transaction).
func saveAccount(ctx context.Context, accounts app.AccountRepository, account *domain.Account) error {
	if err := accounts.Update(ctx, account); err != nil {
		return err
	}
	return writeEvents(ctx, account.PullEvents())
}

// writeEvents ghi mỗi event một dòng audit_log. Lệnh ẩn danh (đăng nhập, đăng ký…) ghi actor là hệ thống: người thực hiện
// chưa xác thực, id tài khoản bị tác động nằm ở aggregate_id.
func writeEvents(ctx context.Context, events []domain.Event) error {
	if _, signedIn := currentuser.From(ctx); !signedIn {
		ctx = audit.AsSystem(ctx)
	}
	for _, event := range events {
		if err := audit.Write(ctx, audit.Entry{Action: event.Action, AggregateType: event.AggregateType, AggregateID: event.AggregateID,
			Payload: event.Payload}); err != nil {
			return err
		}
	}
	return nil
}

// addAccount lưu tài khoản mới, phát identity.AccountRegistered.v1 qua outbox và ghi audit.
func addAccount(ctx context.Context, accounts app.AccountRepository, events app.EventPublisher, account *domain.Account) error {
	if err := accounts.Add(ctx, account); err != nil {
		return err
	}
	event := contracts.AccountRegisteredV1{AccountID: account.ID(), Kind: string(account.Kind())}
	if err := events.Publish(ctx, contracts.AccountRegisteredType, event); err != nil {
		return err
	}
	return writeEvents(ctx, account.PullEvents())
}

// newID sinh UUIDv7 cho bản ghi mới.
func newID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("command: sinh id: %w", err)
	}
	return id.String(), nil
}

// recordFailure ghi một lần sai vào bộ đếm đã khoá.
func recordFailure(ctx context.Context, throttles app.LoginThrottleRepository, throttle *domain.LoginThrottle, threshold int32, now time.Time) error {
	throttle.RecordFailure(threshold, now)
	return throttles.Save(ctx, throttle)
}

// resetThrottle xoá bộ đếm sau khi nhập đúng (không ghi gì nếu chưa có lần sai).
func resetThrottle(ctx context.Context, throttles app.LoginThrottleRepository, throttle *domain.LoginThrottle) error {
	if !throttle.Stored() || throttle.Failures() == 0 {
		return nil
	}
	throttle.Reset()
	return throttles.Save(ctx, throttle)
}

// callerAccountID trả id tài khoản của người gọi; ẩn danh hoặc sub không phải UUID → domain.ErrUnauthenticated.
func callerAccountID(ctx context.Context) (string, currentuser.User, error) {
	user, ok := currentuser.From(ctx)
	if !ok {
		return "", user, domain.ErrUnauthenticated
	}
	if _, err := uuid.Parse(user.ID); err != nil {
		return "", user, domain.ErrUnauthenticated
	}
	return user.ID, user, nil
}

// lockCallerAccount khoá tài khoản của người gọi; tài khoản không còn → domain.ErrUnauthenticated.
func lockCallerAccount(ctx context.Context, accounts app.AccountRepository) (*domain.Account, currentuser.User, error) {
	accountID, user, err := callerAccountID(ctx)
	if err != nil {
		return nil, user, err
	}
	account, found, err := accounts.GetForUpdate(ctx, accountID)
	if err != nil {
		return nil, user, err
	}
	if !found {
		return nil, user, domain.ErrUnauthenticated
	}
	return account, user, nil
}
