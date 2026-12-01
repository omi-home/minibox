package store

import (
	"context"
	"slices"

	"minibox/services/identity/internal/domain"
)

// RoleRepository cài app.RoleRepository và app.PermissionReader bằng sqlc trên transaction của uow.Do (đọc thấy phân công vừa
// ghi và khoá dòng của lệnh). Không giữ trạng thái.
type RoleRepository struct{}

// GetByCode tải vai trò kèm mã quyền.
func (RoleRepository) GetByCode(ctx context.Context, code string) (*domain.Role, bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, false, err
	}
	row, err := queries.GetRoleByCode(ctx, code)
	if ok, err := found(err); !ok {
		return nil, false, wrap("tải vai trò", err)
	}
	kind, err := domain.ParseKind(row.Kind)
	if err != nil {
		return nil, false, err
	}
	permissions, err := queries.ListRolePermissions(ctx, row.ID)
	if err != nil {
		return nil, false, wrap("tải quyền của vai trò", err)
	}
	return domain.RestoreRole(row.ID, row.Code, kind, permissions), true, nil
}

// Codes trả id → mã của mọi vai trò.
func (RoleRepository) Codes(ctx context.Context) (map[string]string, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := queries.ListRoleCodes(ctx)
	if err != nil {
		return nil, wrap("tải mã vai trò", err)
	}
	codes := make(map[string]string, len(rows))
	for _, row := range rows {
		codes[row.ID] = row.Code
	}
	return codes, nil
}

// ForAccount cài app.PermissionReader: phạm vi → mã quyền không trùng, sắp ordinal.
func (RoleRepository) ForAccount(ctx context.Context, accountID string) (map[string][]string, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := queries.ListAccountPermissions(ctx, accountID)
	if err != nil {
		return nil, wrap("đọc quyền hiệu lực", err)
	}
	permissions := map[string][]string{}
	for _, row := range rows {
		permissions[row.Scope] = append(permissions[row.Scope], row.PermissionCode)
	}
	for _, codes := range permissions {
		slices.Sort(codes) // ordinal, không phụ thuộc collation của database
	}
	return permissions, nil
}
