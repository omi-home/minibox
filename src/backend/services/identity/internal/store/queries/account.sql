-- name: GetAccountForUpdate :one
SELECT id, kind, email, username, password_hash, email_verified_at, locale, time_zone, full_name, phone, version FROM account WHERE id = $1 FOR UPDATE;

-- name: GetMFA :one
SELECT secret_enc, confirmed_at, last_used_step FROM mfa_totp WHERE account_id = $1;

-- name: ListRecoveryCodes :many
SELECT code_hash, used_at FROM mfa_recovery_code WHERE account_id = $1 ORDER BY code_hash;

-- name: GetEmailVerification :one
SELECT code_hash, token_hash, expires_at, failed_attempts FROM email_verification WHERE account_id = $1;

-- name: GetPasswordReset :one
SELECT token_hash, expires_at FROM password_reset WHERE account_id = $1;

-- name: GetExternalLinkRequest :one
SELECT provider, subject, token_hash, code_hash, expires_at, failed_attempts, codes_sent FROM external_link_request WHERE account_id = $1;

-- name: ListAssignments :many
SELECT role_id, scope, granted_by FROM role_assignment WHERE account_id = $1 ORDER BY role_id, scope;

-- name: ListExternalLogins :many
SELECT provider, subject FROM external_login WHERE account_id = $1 ORDER BY provider, subject;

-- name: FindAccountIDByLogin :one
SELECT id FROM account WHERE email = sqlc.arg(login) OR username = sqlc.arg(login) LIMIT 1;

-- name: FindAccountIDByExternalLogin :one
SELECT account_id FROM external_login WHERE provider = $1 AND subject = $2;

-- name: FindAccountIDByEmailVerificationToken :one
SELECT account_id FROM email_verification WHERE token_hash = $1;

-- name: FindAccountIDByPasswordResetToken :one
SELECT account_id FROM password_reset WHERE token_hash = $1;

-- name: FindAccountIDByExternalLinkToken :one
SELECT account_id FROM external_link_request WHERE token_hash = $1;

-- name: InsertAccount :exec
INSERT INTO account (id, kind, email, username, password_hash, email_verified_at, locale, time_zone, full_name, phone, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 0);

-- name: UpdateAccount :execrows
UPDATE account SET password_hash = $2, email_verified_at = $3, locale = $4, time_zone = $5, full_name = $6, phone = $7, version = version + 1
WHERE id = $1 AND version = $8;

-- name: UpsertMFA :exec
INSERT INTO mfa_totp (account_id, secret_enc, confirmed_at, last_used_step) VALUES ($1, $2, $3, $4)
ON CONFLICT (account_id) DO UPDATE SET secret_enc = EXCLUDED.secret_enc, confirmed_at = EXCLUDED.confirmed_at,
  last_used_step = EXCLUDED.last_used_step;

-- name: DeleteMFA :exec
DELETE FROM mfa_totp WHERE account_id = $1;

-- name: DeleteRecoveryCodes :exec
DELETE FROM mfa_recovery_code WHERE account_id = $1;

-- name: InsertRecoveryCode :exec
INSERT INTO mfa_recovery_code (account_id, code_hash, used_at) VALUES ($1, $2, $3);

-- name: UpsertEmailVerification :exec
INSERT INTO email_verification (account_id, code_hash, token_hash, expires_at, failed_attempts) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (account_id) DO UPDATE SET code_hash = EXCLUDED.code_hash, token_hash = EXCLUDED.token_hash,
  expires_at = EXCLUDED.expires_at, failed_attempts = EXCLUDED.failed_attempts;

-- name: DeleteEmailVerification :exec
DELETE FROM email_verification WHERE account_id = $1;

-- name: UpsertPasswordReset :exec
INSERT INTO password_reset (account_id, token_hash, expires_at) VALUES ($1, $2, $3)
ON CONFLICT (account_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at;

-- name: DeletePasswordReset :exec
DELETE FROM password_reset WHERE account_id = $1;

-- name: UpsertExternalLinkRequest :exec
INSERT INTO external_link_request (account_id, provider, subject, token_hash, code_hash, expires_at, failed_attempts, codes_sent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (account_id) DO UPDATE SET provider = EXCLUDED.provider, subject = EXCLUDED.subject, token_hash = EXCLUDED.token_hash,
  code_hash = EXCLUDED.code_hash, expires_at = EXCLUDED.expires_at, failed_attempts = EXCLUDED.failed_attempts,
  codes_sent = EXCLUDED.codes_sent;

-- name: DeleteExternalLinkRequest :exec
DELETE FROM external_link_request WHERE account_id = $1;

-- name: InsertAssignment :exec
INSERT INTO role_assignment (account_id, role_id, scope, granted_by) VALUES ($1, $2, $3, $4);

-- name: DeleteAssignment :exec
DELETE FROM role_assignment WHERE account_id = $1 AND role_id = $2 AND scope = $3;

-- name: InsertExternalLogin :exec
INSERT INTO external_login (provider, subject, account_id) VALUES ($1, $2, $3);

-- name: DeleteExternalLogin :exec
DELETE FROM external_login WHERE provider = $1 AND subject = $2 AND account_id = $3;

-- name: LockGlobalOwners :exec
-- Khoá tuần tự mọi lệnh thu hồi owner phạm vi * tới hết transaction (hai quản trị thu hồi nhau song song không cùng lọt).
SELECT pg_advisory_xact_lock(hashtext('identity.global-owner'));

-- name: CountGlobalOwners :one
SELECT count(*) FROM role_assignment ra JOIN role r ON r.id = ra.role_id WHERE r.code = 'owner' AND ra.scope = '*';

-- name: GetAccountPreferences :one
SELECT locale, time_zone FROM account WHERE id = $1;

-- name: GetAccountProfile :one
SELECT kind, email, username, email_verified_at, full_name, phone FROM account WHERE id = $1;
