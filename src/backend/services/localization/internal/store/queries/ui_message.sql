-- name: GetUIMessageForUpdate :one
SELECT id, namespace, key, locale_code, draft_text, published_text, published_at, updated_at, version
FROM ui_message WHERE namespace = $1 AND key = $2 AND locale_code = $3 FOR UPDATE;

-- name: ListPendingUIMessagesForUpdate :many
SELECT id, namespace, key, locale_code, draft_text, published_text, published_at, updated_at, version
FROM ui_message WHERE namespace = $1 AND locale_code = $2 AND published_text IS DISTINCT FROM draft_text
ORDER BY key FOR UPDATE;

-- name: InsertUIMessage :exec
INSERT INTO ui_message (id, namespace, key, locale_code, draft_text, published_text, published_at, updated_at, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: UpdateUIMessage :execrows
UPDATE ui_message SET draft_text = $2, published_text = $3, published_at = $4, updated_at = $5, version = version + 1
WHERE id = $1 AND version = $6;

-- name: ListPublishedUIMessages :many
SELECT locale_code, key, published_text::text AS published_text FROM ui_message
WHERE namespace = $1 AND locale_code = ANY(@locale_codes::text[]) AND published_text IS NOT NULL;

-- name: ListUIMessages :many
SELECT id, namespace, key, locale_code, draft_text, published_text, published_at, updated_at, version
FROM ui_message
WHERE namespace = $1 AND (sqlc.narg(locale_code)::text IS NULL OR locale_code = sqlc.narg(locale_code))
ORDER BY key, locale_code;
