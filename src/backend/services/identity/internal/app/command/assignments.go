package command

import (
	"context"
	"strings"

	"minibox/pkg/authz"
	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// Lệnh quản trị phân công vai trò (spec §3.6). Route đòi identity.assignment.manage ở bất kỳ phạm vi và xác thực lại có MFA;
// lệnh kiểm tiếp quyền trong đúng phạm vi của phân công. Trigger DB thu hồi refresh token của người bị đổi phân công.

// AssignmentInput là tài khoản bị đổi phân công, mã vai trò và phạm vi ("*", "wh:n", "farm:n").
type AssignmentInput struct {
	AccountID, Role, Scope string
}

// Validate kiểm vai trò và phạm vi không rỗng, tối đa 64 ký tự (cú pháp phạm vi kiểm sau bước quyền). Trả lỗi ValidationFailedCode.
func (input AssignmentInput) Validate() error {
	if strings.TrimSpace(input.Role) == "" || strings.TrimSpace(input.Scope) == "" || tooLong(input.Role, roleCodeMaxLength) || tooLong(input.Scope, roleCodeMaxLength) {
		return invalid("Vai trò và phạm vi bắt buộc, tối đa 64 ký tự.")
	}
	return nil
}

// authorize tải vai trò và đòi người gọi có quyền quản trị cùng mọi quyền của vai trò ở phạm vi (phạm vi là dữ liệu của chính
// phân công), không đổi phân công của chính mình. Vai trò không có thì chỉ đòi quyền quản trị (để thay đổi trả 404 sau đó).
// Trả vai trò (nil nếu không có), id người gọi; lỗi domain.ErrAssignmentForbidden.
func authorizeAssignment(ctx context.Context, roles app.RoleRepository, input AssignmentInput) (*domain.Role, string, error) {
	role, found, err := roles.GetByCode(ctx, input.Role)
	if err != nil {
		return nil, "", err
	}
	var rolePermissions []string
	if found {
		rolePermissions = role.Permissions()
	} else {
		role = nil
	}
	actorID, _, err := callerAccountID(ctx)
	if err != nil {
		return nil, "", domain.ErrAssignmentForbidden
	}
	required := domain.RequiredAssignmentPermissions(rolePermissions)
	hasPermission := func(permission string) bool { return authz.Ensure(ctx, permission, input.Scope) == nil }
	if err := domain.CanChangeAssignment(actorID, input.AccountID, required, hasPermission); err != nil {
		return nil, "", err
	}
	return role, actorID, nil
}

// GrantAssignment gán vai trò trong phạm vi cho tài khoản.
type GrantAssignment struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	roles      app.RoleRepository
}

// NewGrantAssignment ghép handler từ các port (gọi ở cmd/identity).
func NewGrantAssignment(unitOfWork app.UnitOfWork, accounts app.AccountRepository, roles app.RoleRepository) *GrantAssignment {
	return &GrantAssignment{unitOfWork: unitOfWork, accounts: accounts, roles: roles}
}

// Handle gán (thành công cả khi đã có), ghi audit phân công trước/sau. Lỗi domain.ErrAssignmentForbidden,
// domain.ErrAssignmentInvalidScope, domain.ErrAssignmentKindMismatch, domain.ErrAssignmentNotFound.
func (handler *GrantAssignment) Handle(ctx context.Context, input AssignmentInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		role, actorID, err := authorizeAssignment(ctx, handler.roles, input)
		if err != nil {
			return err
		}
		if !domain.IsValidScope(input.Scope) {
			return domain.ErrAssignmentInvalidScope
		}
		account, found, err := handler.accounts.GetForUpdate(ctx, input.AccountID)
		if err != nil {
			return err
		}
		if !found || role == nil {
			return domain.ErrAssignmentNotFound
		}
		codes, err := handler.roles.Codes(ctx)
		if err != nil {
			return err
		}
		granted, err := account.Grant(role, input.Scope, actorID, codes)
		if err != nil || !granted {
			return err
		}
		return saveAccount(ctx, handler.accounts, account)
	})
}

// RevokeAssignment thu hồi một phân công của tài khoản.
type RevokeAssignment struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	roles      app.RoleRepository
}

// NewRevokeAssignment ghép handler từ các port (gọi ở cmd/identity).
func NewRevokeAssignment(unitOfWork app.UnitOfWork, accounts app.AccountRepository, roles app.RoleRepository) *RevokeAssignment {
	return &RevokeAssignment{unitOfWork: unitOfWork, accounts: accounts, roles: roles}
}

// Handle thu hồi và ghi audit trước/sau. Không thu hồi phân công owner phạm vi "*" cuối cùng (khoá tuần tự các lệnh đó để hai quản
// trị thu hồi nhau song song không cùng lọt, finding 173.77). Lỗi domain.ErrAssignmentForbidden, domain.ErrAssignmentNotFound,
// domain.ErrLastOwner.
func (handler *RevokeAssignment) Handle(ctx context.Context, input AssignmentInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		role, _, err := authorizeAssignment(ctx, handler.roles, input)
		if err != nil {
			return err
		}
		account, found, err := handler.accounts.GetForUpdate(ctx, input.AccountID)
		if err != nil {
			return err
		}
		if !found || role == nil {
			return domain.ErrAssignmentNotFound
		}
		if role.Code() == domain.OwnerRoleCode && input.Scope == domain.GlobalScope && account.HasAssignment(role.ID(), input.Scope) {
			owners, err := handler.accounts.LockGlobalOwners(ctx)
			if err != nil {
				return err
			}
			if owners <= 1 {
				return domain.ErrLastOwner
			}
		}
		codes, err := handler.roles.Codes(ctx)
		if err != nil {
			return err
		}
		if err := account.Revoke(role, input.Scope, codes); err != nil {
			return err
		}
		return saveAccount(ctx, handler.accounts, account)
	})
}
