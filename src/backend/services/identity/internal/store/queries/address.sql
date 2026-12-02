-- name: GetAddressForUpdate :one
SELECT id, account_id, recipient_name, phone, line, ward, province, is_default, version FROM address WHERE id = $1 FOR UPDATE;

-- name: CountAddresses :one
SELECT count(*) FROM address WHERE account_id = $1;

-- name: ClearDefaultAddress :exec
UPDATE address SET is_default = false, version = version + 1 WHERE account_id = $1 AND is_default AND id <> $2;

-- name: InsertAddress :exec
INSERT INTO address (id, account_id, recipient_name, phone, line, ward, province, is_default, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0);

-- name: UpdateAddress :execrows
UPDATE address SET recipient_name = $2, phone = $3, line = $4, ward = $5, province = $6, is_default = $7, version = version + 1
WHERE id = $1 AND version = $8;

-- name: DeleteAddress :exec
DELETE FROM address WHERE id = $1;

-- name: ListAddresses :many
SELECT id, recipient_name, phone, line, ward, province, is_default FROM address WHERE account_id = $1 ORDER BY is_default DESC, id;
