-- name: LockThrottleKey :exec
-- Khoá advisory theo transaction: FOR UPDATE không khoá được dòng chưa tồn tại (lần sai đầu tiên song song).
SELECT pg_advisory_xact_lock(hashtext(sqlc.arg(key)::text));

-- name: GetThrottle :one
SELECT key, failures, last_failure_at, locked_until FROM login_throttle WHERE key = $1;

-- name: UpsertThrottle :exec
INSERT INTO login_throttle (key, failures, last_failure_at, locked_until) VALUES ($1, $2, $3, $4)
ON CONFLICT (key) DO UPDATE SET failures = EXCLUDED.failures, last_failure_at = EXCLUDED.last_failure_at,
  locked_until = EXCLUDED.locked_until, version = login_throttle.version + 1;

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
