-- name: GetMediaImageForUpdate :one
SELECT id, file_name, kind, declared_size, status, created_by, created_at, updated_at, version
FROM media_image WHERE id = $1 FOR UPDATE;

-- name: InsertMediaImage :exec
INSERT INTO media_image (id, file_name, kind, declared_size, status, created_by, created_at, updated_at, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: UpdateMediaImageStatus :execrows
UPDATE media_image SET status = $2, updated_at = $3, version = version + 1
WHERE id = $1 AND version = $4;

-- name: GetMediaImage :one
SELECT id, file_name, status, reject_reason, width, height FROM media_image WHERE id = $1;

-- name: ListMediaRenditions :many
SELECT width, height, format, key, size FROM media_rendition WHERE media_id = $1 ORDER BY width, format;
