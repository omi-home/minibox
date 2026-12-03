-- name: GetMediaImageForUpdate :one
SELECT id, file_name, kind, declared_size, status, created_by, created_at, updated_at, version
FROM media_image WHERE id = $1 FOR UPDATE;

-- name: InsertMediaImage :exec
INSERT INTO media_image (id, file_name, kind, declared_size, status, created_by, created_at, updated_at, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: NextProcessingMediaImage :one
-- Ảnh chờ xử lý cũ nhất ngoài @skip; dòng đang bị worker khác khoá thì bỏ qua.
SELECT id, file_name, kind, declared_size, status, created_by, created_at, updated_at, version
FROM media_image
WHERE status = 'processing' AND NOT (id = ANY(@skip::uuid[]))
ORDER BY updated_at, id
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- name: UpdateMediaImage :execrows
UPDATE media_image
SET status = @status, reject_reason = sqlc.narg(reject_reason), sha256 = sqlc.narg(sha256), width = sqlc.narg(width),
  height = sqlc.narg(height), updated_at = @updated_at, version = version + 1
WHERE id = @id AND version = @version;

-- name: InsertMediaRendition :exec
INSERT INTO media_rendition (media_id, key, width, height, format, size) VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetMediaImage :one
SELECT id, file_name, status, reject_reason, width, height FROM media_image WHERE id = $1;

-- name: ListMediaRenditions :many
SELECT width, height, format, key, size FROM media_rendition WHERE media_id = $1 ORDER BY width, format;

-- name: ListReadyMediaImages :many
SELECT id, width::integer AS width, height::integer AS height FROM media_image
WHERE id = ANY(sqlc.arg('ids')::uuid[]) AND status = 'ready' AND width IS NOT NULL AND height IS NOT NULL;

-- name: ListRenditionsOf :many
SELECT media_id, width, height, format, key, size FROM media_rendition
WHERE media_id = ANY(sqlc.arg('ids')::uuid[]) ORDER BY media_id, width, format;
