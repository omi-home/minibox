-- name: LockThrottleKey :exec
-- Khoá advisory theo transaction: FOR UPDATE không khoá được dòng chưa tồn tại (lần sai đầu tiên song song).
SELECT pg_advisory_xact_lock(hashtext(sqlc.arg(key)::text));

-- name: GetThrottle :one
SELECT key, failures, last_failure_at, locked_until FROM login_throttle WHERE key = $1;

-- name: UpsertThrottle :exec
INSERT INTO login_throttle (key, failures, last_failure_at, locked_until) VALUES ($1, $2, $3, $4)
ON CONFLICT (key) DO UPDATE SET failures = EXCLUDED.failures, last_failure_at = EXCLUDED.last_failure_at,
  locked_until = EXCLUDED.locked_until, version = login_throttle.version + 1;
