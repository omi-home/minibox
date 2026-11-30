// Package authz kiểm quyền của người gọi trong ctx (spec §3.5, §3.6). Gói thuần: chỉ đọc currentuser, trả *apperr.Error.
//
// Hai tầng: trên route, bọc các hàm kiểm bằng httpx.Guard (vd. httpx.Guard(authz.Permission("x")));
// trong handler app, gọi Ensure với phạm vi lấy từ bản ghi đã tải.
package authz

import (
	"context"
	"slices"
	"time"

	"minibox/pkg/apperr"
	"minibox/pkg/currentuser"
)

// Lỗi trả về; mã giữ như bản .NET để BFF/frontend không phải đổi.
var (
	ErrUnauthenticated = apperr.New(apperr.Unauthorized, "auth.unauthenticated", "Cần đăng nhập")
	ErrMFARequired     = apperr.New(apperr.Forbidden, "mfa_required", "Nhân viên phải đăng ký và xác thực MFA")
	ErrForbidden       = apperr.New(apperr.Forbidden, "auth.forbidden", "Không có quyền thực hiện thao tác này")
	ErrStepUpRequired  = apperr.New(apperr.StepUpRequired, "step_up_required", "Cần xác thực lại")
)

// clockSkew là độ lệch đồng hồ chấp nhận cho auth_time ở tương lai.
const clockSkew = 30 * time.Second

// Authenticated kiểm ctx có người gọi; người không phải khách mà chưa MFA bị chặn.
// Chỉ kind "customer" được miễn MFA; kind lạ/thiếu bị ép như nhân viên (fail-closed).
// Trả ErrUnauthenticated hoặc ErrMFARequired. Endpoint đăng ký MFA của identity không dùng hàm này.
func Authenticated(ctx context.Context) error {
	_, err := authenticatedUser(ctx)
	return err
}

func authenticatedUser(ctx context.Context) (currentuser.User, error) {
	user, ok := currentuser.From(ctx)
	if !ok {
		return user, ErrUnauthenticated
	}
	if user.Kind != "customer" && !user.HasMFA() {
		return user, ErrMFARequired
	}
	return user, nil
}

// Permission trả hàm kiểm: như Authenticated và người gọi có permission ở ít nhất một phạm vi, nếu không trả ErrForbidden.
// Phạm vi dữ liệu kiểm tiếp bằng Ensure trong handler sau khi tải bản ghi.
func Permission(permission string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		user, err := authenticatedUser(ctx)
		if err != nil {
			return err
		}
		for _, permissions := range user.Permissions {
			if slices.Contains(permissions, permission) {
				return nil
			}
		}
		return ErrForbidden
	}
}

// RecentMFA trả hàm kiểm cho endpoint nhạy cảm (đổi quyền, hoàn tiền, …): như Authenticated và phiên có MFA,
// xác thực trong maxAge gần nhất (auth_time ở tương lai quá 30 giây bị coi là sai); không đạt trả ErrStepUpRequired.
func RecentMFA(maxAge time.Duration) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		user, err := authenticatedUser(ctx)
		if err != nil {
			return err
		}
		age := time.Since(user.AuthenticatedAt)
		if !user.HasMFA() || user.AuthenticatedAt.IsZero() || age > maxAge || age < -clockSkew {
			return ErrStepUpRequired
		}
		return nil
	}
}

// Ensure kiểm người gọi có permission ở phạm vi "*" hoặc scope (vd. "wh:2" lấy từ bản ghi đã tải, không lấy từ input client).
// scope rỗng chỉ khớp "*". Trả ErrUnauthenticated nếu ẩn danh, ErrForbidden nếu thiếu quyền.
func Ensure(ctx context.Context, permission, scope string) error {
	user, ok := currentuser.From(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	if slices.Contains(user.Permissions["*"], permission) || scope != "" && slices.Contains(user.Permissions[scope], permission) {
		return nil
	}
	return ErrForbidden
}
