package main

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"minibox/pkg/uow"
	"minibox/services/identity/internal/domain"
	"minibox/services/identity/internal/store"
)

// assign gán vai trò role ở các phạm vi bằng SQL (như seed/migration).
func (harness *harness) assign(accountID, role string, scopes ...string) {
	harness.t.Helper()
	for _, scope := range scopes {
		harness.exec("INSERT INTO role_assignment (account_id, role_id, scope) SELECT '" + accountID + "', id, '" + scope + "' FROM role WHERE code = '" + role + "'")
	}
}

func (harness *harness) rolePermissions(role string) []string {
	harness.t.Helper()
	return scalar[[]string](harness, "SELECT array_agg(permission_code ORDER BY permission_code COLLATE \"C\") FROM role_permission rp JOIN role r ON r.id = rp.role_id WHERE r.code = '"+role+"'")
}

func TestMoHinhQuyen(t *testing.T) {
	harness := newHarness(t)
	staffID := harness.addAccount(domain.KindStaff, "kho@minibox.vn", "", true, true)

	t.Run("ac203_6 seed đủ 11 vai trò mẫu theo BRD §3", func(t *testing.T) {
		roles := scalar[[]string](harness, "SELECT array_agg(code ORDER BY code) FROM role")
		want := []string{"content", "customer", "engineering", "finance", "guest", "owner", "production", "purchasing", "qc", "sales", "warehouse"}
		if !slices.Equal(roles, want) {
			t.Fatal(roles)
		}
	})

	t.Run("ac203_6 vai trò nhân viên có quyền theo BRD §3; chủ shop có mọi quyền; mã quyền dạng miền.tài-nguyên.hành-động", func(t *testing.T) {
		for name, sql := range map[string]string{
			"mã quyền sai dạng":         "SELECT count(*) FROM permission WHERE code !~ '^[a-z]+(-[a-z]+)*\\.[a-z]+(-[a-z]+)*\\.[a-z]+(-[a-z]+)*$'",
			"vai trò nhân viên rỗng":    "SELECT count(*) FROM role r WHERE r.kind = 'staff' AND NOT EXISTS (SELECT 1 FROM role_permission rp WHERE rp.role_id = r.id)",
			"owner thiếu quyền":         "SELECT count(*) FROM permission p WHERE NOT EXISTS (SELECT 1 FROM role_permission rp JOIN role r ON r.id = rp.role_id WHERE r.code = 'owner' AND rp.permission_code = p.code)",
			"kỹ thuật có thu/chi, PII":  "SELECT count(*) FROM role_permission rp JOIN role r ON r.id = rp.role_id WHERE r.code = 'engineering' AND (rp.permission_code LIKE 'finance.%' OR rp.permission_code = 'customer.pii.read')",
			"bán hàng tự xác nhận tiền": "SELECT count(*) FROM role_permission rp JOIN role r ON r.id = rp.role_id WHERE r.code = 'sales' AND rp.permission_code = 'finance.payment.confirm'",
		} {
			if count := scalar[int64](harness, sql); count != 0 {
				t.Errorf("%s: %d", name, count)
			}
		}
		if !slices.Contains(harness.rolePermissions("warehouse"), "inventory.adjustment.create") {
			t.Fatal("kho phải có inventory.adjustment.create")
		}
	})

	t.Run("mã quyền sai dạng và phạm vi phân công sai dạng bị CHECK từ chối", func(t *testing.T) {
		for _, code := range []string{"inventory.adjustment", "Inventory.adjustment.approve", "inventory..approve", "inventory.adjustment.approve.extra", "inventory.adjustment_x.approve"} {
			if execute(harness.migrator, "INSERT INTO permission (code, description) VALUES ('"+code+"', 'x')") == nil {
				t.Errorf("%s phải bị chặn", code)
			}
		}
		for _, scope := range []string{"all", "wh:", "wh:0", "kho:1", "wh:1,wh:2", ""} {
			if execute(harness.migrator, "INSERT INTO role_assignment (account_id, role_id, scope) SELECT '"+staffID+"', id, '"+scope+"' FROM role WHERE code = 'qc'") == nil {
				t.Errorf("phạm vi %q phải bị chặn", scope)
			}
		}
	})

	t.Run("ac203_1 nhiều phân công → hợp các quyền, gom theo phạm vi", func(t *testing.T) {
		harness.assign(staffID, "warehouse", "wh:1", "wh:2")
		harness.assign(staffID, "qc", "wh:1")
		harness.assign(staffID, "production", "farm:3")
		harness.assign(staffID, "content", "*")
		otherID := harness.addAccount(domain.KindStaff, "khac@minibox.vn", "", false, true)
		harness.assign(otherID, "finance", "*")
		var permissions map[string][]string
		if err := uow.New(harness.pool).Do(context.Background(), func(ctx context.Context) error {
			var err error
			permissions, err = store.RoleRepository{}.ForAccount(ctx, staffID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		warehouseAndQC := append(harness.rolePermissions("warehouse"), harness.rolePermissions("qc")...)
		slices.Sort(warehouseAndQC)
		warehouseAndQC = slices.Compact(warehouseAndQC)
		if len(permissions) != 4 || !slices.Equal(permissions["wh:1"], warehouseAndQC) || !slices.Equal(permissions["wh:2"], harness.rolePermissions("warehouse")) ||
			!slices.Equal(permissions["farm:3"], harness.rolePermissions("production")) || !slices.Equal(permissions["*"], harness.rolePermissions("content")) {
			t.Fatalf("%v", permissions)
		}
		// Claim perms của access token cấp khi đăng nhập là đúng tập này.
		harness.exec("DELETE FROM role_assignment WHERE account_id = '" + otherID + "'")
	})

	t.Run("ac203_4 thêm/sửa/xoá phân công hoặc đổi quyền của vai trò thu hồi refresh token của người bị ảnh hưởng", func(t *testing.T) {
		bystander := harness.addAccount(domain.KindStaff, "ngoai@minibox.vn", "", true, true)
		_ = bystander
		bystanderSession := harness.mustLogin("ngoai@minibox.vn")
		// Thứ tự cố định: đổi quyền vai trò cần người có phân công warehouse (thêm ở bước đầu).
		for _, change := range []struct{ name, sql string }{
			{"thêm phân công", "INSERT INTO role_assignment (account_id, role_id, scope) SELECT '" + staffID + "', id, 'wh:9' FROM role WHERE code = 'warehouse'"},
			{"sửa phân công", "UPDATE role_assignment SET scope = 'wh:8' WHERE account_id = '" + staffID + "' AND scope = 'wh:9'"},
			{"thêm quyền vai trò", "INSERT INTO role_permission (role_id, permission_code) SELECT id, 'finance.refund.create' FROM role WHERE code = 'warehouse'"},
			{"xoá quyền vai trò", "DELETE FROM role_permission WHERE permission_code = 'inventory.issue.create' AND role_id = (SELECT id FROM role WHERE code = 'warehouse')"},
			{"xoá phân công", "DELETE FROM role_assignment WHERE account_id = '" + staffID + "'"},
		} {
			session := harness.mustLogin("kho@minibox.vn")
			harness.exec(change.sql)
			if status, _ := harness.refresh(session.RefreshToken); status != http.StatusUnauthorized {
				t.Errorf("%s: refresh token phải bị thu hồi", change.name)
			}
		}
		if status, _ := harness.refresh(bystanderSession.RefreshToken); status != http.StatusOK {
			t.Fatal("người không bị đổi quyền giữ phiên")
		}
	})
}

func TestQuanTriPhanCong(t *testing.T) {
	harness := newHarness(t)
	adminID := harness.addAccount(domain.KindStaff, "admin@minibox.vn", "", true, true)
	staffID := harness.addAccount(domain.KindStaff, "kho@minibox.vn", "", true, true)
	manager := func(scope, role string, authAge time.Duration) string {
		return harness.token(adminID, domain.KindStaff, map[string][]string{scope: append(harness.rolePermissions(role), domain.AssignmentManagePermission)}, authAge)
	}
	owner := func() string { return manager("*", "owner", 0) }
	grant := func(token, role, scope, accountID string) int {
		status, _ := harness.post("/admin/accounts/"+accountID+"/assignments", map[string]string{"role": role, "scope": scope}, token)
		return status
	}
	revoke := func(token, role, scope, accountID string) int {
		status, _ := harness.send(http.MethodDelete, "/admin/accounts/"+accountID+"/assignments/"+role+"/"+url.PathEscape(scope), nil, token)
		return status
	}

	t.Run("ac203_5 gán/thu hồi ghi audit (ai, lúc nào, trước/sau); gán trùng không audit", func(t *testing.T) {
		token := owner()
		start := time.Now().Add(-time.Second).UTC().Format(time.RFC3339)
		for _, status := range []int{grant(token, "warehouse", "wh:1", staffID), grant(token, "qc", "wh:1", staffID), grant(token, "qc", "wh:1", staffID),
			revoke(token, "warehouse", "wh:1", staffID)} {
			if status != http.StatusNoContent {
				t.Fatal(status)
			}
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE aggregate_type = 'Account' AND aggregate_id = '"+staffID+"' AND actor = '"+adminID+"' AND occurred_at >= '"+start+"'"); count != 3 {
			t.Fatal(count)
		}
		revoked := jsonText(t, domain.AssignmentChangedPayload{Role: "warehouse", Scope: "wh:1",
			Before: []domain.AssignmentItem{{Role: "qc", Scope: "wh:1"}, {Role: "warehouse", Scope: "wh:1"}}, After: []domain.AssignmentItem{{Role: "qc", Scope: "wh:1"}}})
		if !scalar[bool](harness, "SELECT payload = '"+revoked+"'::jsonb FROM audit_log WHERE action = 'RoleAssignmentRevoked'") {
			t.Fatal(scalar[string](harness, "SELECT payload::text FROM audit_log WHERE action = 'RoleAssignmentRevoked'"))
		}
		if scalar[string](harness, "SELECT granted_by::text FROM role_assignment WHERE account_id = '"+staffID+"'") != adminID {
			t.Fatal("granted_by")
		}
		harness.exec("DELETE FROM role_assignment WHERE account_id = '" + staffID + "'")
	})

	t.Run("ac203_4 gán phân công qua API thu hồi refresh token của người được gán", func(t *testing.T) {
		session := harness.mustLogin("kho@minibox.vn")
		if grant(owner(), "warehouse", "wh:1", staffID) != http.StatusNoContent {
			t.Fatal("grant")
		}
		if status, _ := harness.refresh(session.RefreshToken); status != http.StatusUnauthorized {
			t.Fatal("phiên người được gán phải bị thu hồi")
		}
		harness.exec("DELETE FROM role_assignment WHERE account_id = '" + staffID + "'")
	})

	t.Run("ac203_2 ac203_3 thiếu quyền quản trị phân công hoặc sai phạm vi kho → 403, đúng kho → 204", func(t *testing.T) {
		if grant(harness.token(adminID, domain.KindStaff, map[string][]string{"*": {"report.dashboard.read"}}, 0), "warehouse", "wh:1", staffID) != http.StatusForbidden {
			t.Fatal("thiếu quyền quản trị")
		}
		warehouseOne := manager("wh:1", "warehouse", 0)
		if grant(warehouseOne, "warehouse", "wh:2", staffID) != http.StatusForbidden || grant(warehouseOne, "warehouse", "*", staffID) != http.StatusForbidden {
			t.Fatal("sai phạm vi")
		}
		if grant(warehouseOne, "warehouse", "wh:1", staffID) != http.StatusNoContent || grant(owner(), "qc", "wh:2", staffID) != http.StatusNoContent {
			t.Fatal("đúng phạm vi")
		}
		if revoke(warehouseOne, "qc", "wh:2", staffID) != http.StatusForbidden {
			t.Fatal("thu hồi ngoài phạm vi")
		}
		harness.exec("DELETE FROM role_assignment WHERE account_id = '" + staffID + "'")
	})

	t.Run("ac203_3 chống leo thang: không gán vai trò có quyền mình không có trong phạm vi; không tự đổi phân công của mình", func(t *testing.T) {
		before := scalar[int64](harness, "SELECT count(*) FROM audit_log")
		warehouseOne := manager("wh:1", "warehouse", 0)
		for _, role := range []string{"owner", "finance", "qc"} {
			if grant(warehouseOne, role, "wh:1", staffID) != http.StatusForbidden {
				t.Errorf("gán %s phải 403", role)
			}
		}
		if grant(owner(), "owner", "*", adminID) != http.StatusForbidden {
			t.Fatal("tự gán cho mình")
		}
		if grant(owner(), "owner", "*", staffID) != http.StatusNoContent || revoke(warehouseOne, "owner", "*", staffID) != http.StatusForbidden {
			t.Fatal("owner")
		}
		if scalar[int64](harness, "SELECT count(*) FROM audit_log")-before != 1 {
			t.Fatal("chỉ một thay đổi được ghi")
		}
	})

	t.Run("173.77 không thu hồi phân công owner phạm vi * cuối cùng", func(t *testing.T) {
		harness.exec("DELETE FROM role_assignment WHERE role_id = (SELECT id FROM role WHERE code = 'owner') AND account_id <> '" + staffID + "'")
		status, content := harness.send(http.MethodDelete, "/admin/accounts/"+staffID+"/assignments/owner/"+url.PathEscape("*"), nil, owner())
		if status != http.StatusConflict || decode[problem](t, content).Code != domain.ErrLastOwner.Code {
			t.Fatalf("%d %s", status, content)
		}
		harness.assign(adminID, "owner", "*")
		if revoke(owner(), "owner", "*", staffID) != http.StatusNoContent {
			t.Fatal("còn owner khác thì thu hồi được")
		}
	})

	t.Run("đổi phân công là thao tác nhạy cảm: MFA quá 5 phút → 401 step_up_required; chưa đăng nhập → 401", func(t *testing.T) {
		if grant(manager("*", "owner", 10*time.Minute), "warehouse", "wh:1", staffID) != http.StatusUnauthorized || grant("", "qc", "*", staffID) != http.StatusUnauthorized {
			t.Fatal("step-up")
		}
	})

	t.Run("phạm vi sai dạng hoặc vai trò khách cho nhân viên → 400; vai trò/tài khoản/phân công không có → 404; thiếu/quá dài → 400", func(t *testing.T) {
		before := scalar[int64](harness, "SELECT count(*) FROM audit_log")
		token := owner()
		type testCase struct {
			role, scope, account string
			want                 int
		}
		missing := "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
		for _, testCase := range []testCase{
			{"warehouse", "wh:0", staffID, http.StatusBadRequest}, {"warehouse", "wh:1\n", staffID, http.StatusBadRequest},
			{"customer", "*", staffID, http.StatusBadRequest}, {"khong-co", "*", staffID, http.StatusNotFound},
			{"qc", "*", missing, http.StatusNotFound}, {"", "wh:1", staffID, http.StatusBadRequest},
		} {
			if status := grant(token, testCase.role, testCase.scope, testCase.account); status != testCase.want {
				t.Errorf("%+v = %d", testCase, status)
			}
		}
		if revoke(token, "qc", "wh:9", staffID) != http.StatusNotFound {
			t.Fatal("thu hồi phân công không có")
		}
		if scalar[int64](harness, "SELECT count(*) FROM audit_log") != before {
			t.Fatal("request lỗi không được ghi audit")
		}
	})
}
