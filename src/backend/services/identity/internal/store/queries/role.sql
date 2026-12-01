-- name: GetRoleByCode :one
SELECT id, code, kind FROM role WHERE code = $1;

-- name: ListRolePermissions :many
SELECT permission_code FROM role_permission WHERE role_id = $1 ORDER BY permission_code;

-- name: ListRoleCodes :many
SELECT id, code FROM role;

-- name: ListAccountPermissions :many
-- Quyền hiệu lực: phân công của tài khoản ⋈ mã quyền của vai trò, không trùng, sắp ordinal.
SELECT DISTINCT ra.scope, rp.permission_code FROM role_assignment ra JOIN role_permission rp ON rp.role_id = ra.role_id
WHERE ra.account_id = $1 ORDER BY ra.scope, rp.permission_code;
