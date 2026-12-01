package domain

import (
	"regexp"
	"slices"
)

// AssignmentManagePermission là mã quyền quản trị phân công (spec §3.6).
const AssignmentManagePermission = "identity.assignment.manage"

// OwnerRoleCode là mã vai trò chủ shop; phân công owner ở phạm vi "*" cuối cùng không được thu hồi (finding 173.77).
const OwnerRoleCode = "owner"

// GlobalScope là phạm vi toàn hệ thống.
const GlobalScope = "*"

// scopePattern là dạng phạm vi phân công: *, wh:<id> hoặc farm:<id> (id nguyên dương ≤ 19 chữ số).
var scopePattern = regexp.MustCompile(`^(\*|(wh|farm):[1-9][0-9]{0,18})$`)

// Role là vai trò (bảng role) và mã quyền của nó (role_permission); danh mục do migration/seed quản, ứng dụng chỉ đọc.
type Role struct {
	id          string
	code        string
	kind        Kind
	permissions []string
}

// RestoreRole dựng vai trò đã lưu; chỉ repository dùng.
func RestoreRole(id, code string, kind Kind, permissions []string) *Role {
	return &Role{id: id, code: code, kind: kind, permissions: slices.Clone(permissions)}
}

// ID trả định danh vai trò.
func (role *Role) ID() string { return role.id }

// Code trả mã vai trò ("warehouse", "qc"…).
func (role *Role) Code() string { return role.code }

// Kind trả loại tài khoản được gán vai trò này.
func (role *Role) Kind() Kind { return role.kind }

// Permissions trả mã quyền của vai trò.
func (role *Role) Permissions() []string { return slices.Clone(role.permissions) }

// IsValidScope cho biết scope đúng dạng *, wh:<id> hoặc farm:<id>.
func IsValidScope(scope string) bool { return scopePattern.MatchString(scope) }

// RequiredAssignmentPermissions trả quyền người gọi phải có trong phạm vi để gán/thu hồi vai trò có rolePermissions:
// AssignmentManagePermission cùng mọi quyền của vai trò, không trùng (chống leo thang đặc quyền).
func RequiredAssignmentPermissions(rolePermissions []string) []string {
	required := append(slices.Clone(rolePermissions), AssignmentManagePermission)
	slices.Sort(required)
	return slices.Compact(required)
}

// CanChangeAssignment quyết định actorID được đổi phân công của targetID: không đổi của chính mình, và hasPermission(quyền)
// phải đúng với mọi quyền trong required. Trả ErrAssignmentForbidden nếu không được.
func CanChangeAssignment(actorID, targetID string, required []string, hasPermission func(permission string) bool) error {
	if actorID == targetID {
		return ErrAssignmentForbidden
	}
	for _, permission := range required {
		if !hasPermission(permission) {
			return ErrAssignmentForbidden
		}
	}
	return nil
}
