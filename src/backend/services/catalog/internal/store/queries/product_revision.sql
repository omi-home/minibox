-- name: GetOpenRevisionForUpdate :one
-- Bản sửa chưa applied (tối đa một mỗi sản phẩm, unique index product_revision_open_idx).
SELECT id, product_id, status, created_by, submitted_by, reject_reason, prices, safety, version
FROM product_revision WHERE product_id = $1 AND status <> 'applied' FOR UPDATE;

-- name: GetOpenRevision :one
SELECT id, product_id, status, created_by, submitted_by, reject_reason, prices, safety, version
FROM product_revision WHERE product_id = $1 AND status <> 'applied';

-- name: InsertRevision :exec
INSERT INTO product_revision (id, product_id, status, created_by, submitted_by, reject_reason, prices, safety, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: UpdateRevision :execrows
UPDATE product_revision SET status = $2, submitted_by = $3, reject_reason = $4, prices = $5, safety = $6, version = version + 1
WHERE id = $1 AND version = $7;
