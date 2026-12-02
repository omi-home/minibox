package authz

import (
	"context"
	"errors"
	"testing"
	"time"

	"minibox/pkg/currentuser"
)

func contextWith(user currentuser.User) context.Context {
	return currentuser.With(context.Background(), user)
}

func staff(permissions map[string][]string, methods ...string) currentuser.User {
	return currentuser.User{ID: "staff-1", Kind: "staff", Permissions: permissions, AuthenticationMethods: methods, AuthenticatedAt: time.Now()}
}

func TestPermission(t *testing.T) {
	check := Permission("inventory.adjustment.approve")
	for name, testCase := range map[string]struct {
		ctx  context.Context
		want error
	}{
		"ẩn danh":             {context.Background(), ErrUnauthenticated},
		"nhân viên chưa MFA":  {contextWith(staff(map[string][]string{"*": {"inventory.adjustment.approve"}}, "pwd")), ErrMFARequired},
		"kind lạ chưa MFA":    {contextWith(currentuser.User{Kind: "Staff", Permissions: map[string][]string{"*": {"inventory.adjustment.approve"}}}), ErrMFARequired},
		"thiếu quyền":         {contextWith(staff(map[string][]string{"*": {"catalog.product.read"}}, "mfa")), ErrForbidden},
		"quyền theo phạm vi":  {contextWith(staff(map[string][]string{"wh:2": {"inventory.adjustment.approve"}}, "mfa")), nil},
		"khách không cần MFA": {contextWith(currentuser.User{Kind: "customer", Permissions: map[string][]string{"*": {"inventory.adjustment.approve"}}}), nil},
	} {
		if err := check(testCase.ctx); !errors.Is(err, testCase.want) {
			t.Errorf("%s: %v, muốn %v", name, err, testCase.want)
		}
	}
	if Authenticated(contextWith(currentuser.User{Kind: "customer"})) != nil || !errors.Is(Authenticated(context.Background()), ErrUnauthenticated) {
		t.Error("Authenticated")
	}
}

func Test_ac200_5_recent_mfa(t *testing.T) {
	check := RecentMFA(5 * time.Minute)
	staffAuthenticatedAgo := func(age time.Duration, methods ...string) context.Context {
		user := staff(nil, methods...)
		user.AuthenticatedAt = time.Now().Add(-age)
		return contextWith(user)
	}
	for name, testCase := range map[string]struct {
		ctx  context.Context
		want error
	}{
		"MFA vừa xong":          {staffAuthenticatedAgo(time.Minute, "pwd", "mfa"), nil},
		"MFA quá 5 phút":        {staffAuthenticatedAgo(6*time.Minute, "mfa"), ErrStepUpRequired},
		"auth_time ở tương lai": {staffAuthenticatedAgo(-time.Hour, "mfa"), ErrStepUpRequired},
		"khách chưa MFA":        {contextWith(currentuser.User{Kind: "customer", AuthenticatedAt: time.Now(), AuthenticationMethods: []string{"pwd"}}), ErrStepUpRequired},
		"ẩn danh":               {context.Background(), ErrUnauthenticated},
	} {
		if err := check(testCase.ctx); !errors.Is(err, testCase.want) {
			t.Errorf("%s: %v, muốn %v", name, err, testCase.want)
		}
	}
}

func TestEnsure(t *testing.T) {
	ctx := contextWith(staff(map[string][]string{"*": {"global.permission"}, "wh:2": {"warehouse.permission"}}, "mfa"))
	for _, testCase := range []struct {
		permission, scope string
		want              error
	}{
		{"global.permission", "wh:9", nil},
		{"global.permission", "", nil},
		{"warehouse.permission", "wh:2", nil},
		{"warehouse.permission", "wh:3", ErrForbidden},
		{"warehouse.permission", "", ErrForbidden},
		{"missing.permission", "*", ErrForbidden},
	} {
		if err := Ensure(ctx, testCase.permission, testCase.scope); !errors.Is(err, testCase.want) {
			t.Errorf("%s@%s: %v", testCase.permission, testCase.scope, err)
		}
	}
	if err := Ensure(context.Background(), "global.permission", ""); !errors.Is(err, ErrUnauthenticated) {
		t.Error(err)
	}
}
