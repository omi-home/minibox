// Package currentuser mang người gọi đã xác thực qua context.Context (spec §3.2, §5.3).
//
// Gói thuần, không phụ thuộc cách xác thực: authn (JWT) ghi User vào ctx; authz, audit, idempotency và tầng app chỉ đọc.
package currentuser

import (
	"context"
	"slices"
	"time"
)

// User là người gọi đã xác thực.
type User struct {
	// ID là định danh tài khoản (claim sub).
	ID string
	// Kind là loại tài khoản: "customer", "staff" hoặc "service".
	Kind string
	// Permissions gom mã quyền theo phạm vi, vd. {"*": […], "wh:2": […]} (spec §3.6).
	Permissions map[string][]string
	// AuthenticatedAt là lúc người dùng xác thực lần gần nhất (claim auth_time); zero nếu không có.
	AuthenticatedAt time.Time
	// AuthenticationMethods là các cách đã xác thực (claim amr), vd. ["pwd", "mfa"].
	AuthenticationMethods []string
}

// HasMFA cho biết phiên đã xác thực MFA.
func (user User) HasMFA() bool { return slices.Contains(user.AuthenticationMethods, "mfa") }

type contextKey struct{}

// With trả ctx mang user.
func With(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, contextKey{}, user)
}

// From trả người gọi trong ctx; ok = false nếu ẩn danh.
func From(ctx context.Context) (user User, ok bool) {
	user, ok = ctx.Value(contextKey{}).(User)
	return user, ok
}
