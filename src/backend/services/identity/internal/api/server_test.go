package api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"minibox/pkg/authz"
	"minibox/pkg/currentuser"
	"minibox/services/identity/internal/api/gen"
)

// Mọi operation trong hợp đồng phải khai luật ở routePolicies (route quên khai bị chặn 403 khi chạy, test bắt sớm); bảng không
// được thừa route không còn trong hợp đồng.
func TestMoiRouteCoLuat(t *testing.T) {
	spec, err := gen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	inSpec := map[string]bool{}
	for path, pathItem := range spec.Paths.Map() {
		for method := range pathItem.Operations() {
			route := strings.ToUpper(method) + " " + path
			inSpec[route] = true
			if _, ok := routePolicies[route]; !ok {
				t.Errorf("route %s chưa khai luật trong routePolicies", route)
			}
		}
	}
	for route := range routePolicies {
		if !inSpec[route] {
			t.Errorf("routePolicies có %s không còn trong hợp đồng", route)
		}
	}
}

// Nhân viên chưa có mfa chỉ dùng được các route đăng ký/xác minh MFA (finding 173.70, ac200_1); route công khai chỉ thuộc /auth/*
// không cần phiên và /.well-known/*.
func TestChiRouteMFABoQuaMFA(t *testing.T) {
	staffWithoutMFA := currentuser.With(context.Background(), currentuser.User{ID: "staff", Kind: "staff", AuthenticationMethods: []string{"pwd"},
		AuthenticatedAt: time.Now(), Permissions: map[string][]string{"*": {"identity.assignment.manage"}}})
	allowedWithoutMFA := map[string]bool{"POST /auth/mfa/verify": true, "POST /auth/mfa/enrollment": true, "POST /auth/mfa/enrollment/confirm": true}
	for route, policy := range routePolicies {
		if policy.check == nil {
			if !strings.Contains(route, " /auth/") && !strings.Contains(route, " /.well-known/") {
				t.Errorf("%s công khai nhưng không thuộc /auth/ hay /.well-known/", route)
			}
			continue
		}
		err := policy.check(staffWithoutMFA)
		if allowedWithoutMFA[route] != (err == nil) {
			t.Errorf("%s với nhân viên chưa mfa: err = %v", route, err)
		}
		if policy.check(context.Background()) == nil {
			t.Errorf("%s phải từ chối ẩn danh", route)
		}
	}
}

func TestQuanTriPhanCongDoiStepUp(t *testing.T) {
	user := currentuser.User{ID: "owner", Kind: "staff", AuthenticationMethods: []string{"pwd", "mfa"},
		Permissions: map[string][]string{"*": {"identity.assignment.manage"}}}
	user.AuthenticatedAt = time.Now().Add(-10 * time.Minute)
	if err := manageAssignments(currentuser.With(context.Background(), user)); !errors.Is(err, authz.ErrStepUpRequired) {
		t.Fatalf("MFA quá 5 phút = %v", err)
	}
	user.AuthenticatedAt = time.Now()
	if err := manageAssignments(currentuser.With(context.Background(), user)); err != nil {
		t.Fatal(err)
	}
	user.Permissions = nil
	if err := manageAssignments(currentuser.With(context.Background(), user)); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("thiếu quyền = %v", err)
	}
}
