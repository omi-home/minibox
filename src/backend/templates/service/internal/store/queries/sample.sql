-- name: InsertSample :exec
INSERT INTO sample (id, name, version) VALUES ($1, $2, $3);

-- name: GetSampleForUpdate :one
SELECT id, name, version FROM sample WHERE id = $1 FOR UPDATE;

-- name: UpdateSample :execrows
UPDATE sample SET name = $2, version = version + 1, updated_at = now() WHERE id = $1 AND version = $3;

-- name: GetSample :one
SELECT id, name, version FROM sample WHERE id = $1;
