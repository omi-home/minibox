-- name: GetRefreshTokenForUpdate :one
SELECT token_hash, family_id, account_id, auth_time, amr, issued_at, expires_at, family_expires_at, used_at, revoked_at
FROM refresh_token WHERE token_hash = $1 FOR UPDATE;

-- name: InsertRefreshToken :exec
INSERT INTO refresh_token (token_hash, family_id, account_id, auth_time, amr, issued_at, expires_at, family_expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: MarkRefreshTokenUsed :exec
UPDATE refresh_token SET used_at = $2, version = version + 1 WHERE token_hash = $1;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_token SET revoked_at = $2, version = version + 1 WHERE family_id = $1 AND revoked_at IS NULL;

-- name: RevokeAccountRefreshTokens :exec
UPDATE refresh_token SET revoked_at = $2, version = version + 1 WHERE account_id = $1 AND revoked_at IS NULL;

-- name: RevokeAccountRefreshTokensExceptFamily :exec
UPDATE refresh_token SET revoked_at = $2, version = version + 1 WHERE account_id = $1 AND family_id <> $3 AND revoked_at IS NULL;
