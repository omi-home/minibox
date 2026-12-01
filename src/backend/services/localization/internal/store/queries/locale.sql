-- name: LockLocales :exec
-- Khoá tuần tự mọi lệnh đổi locale/fallback tới hết transaction (hai lệnh song song ja → ko và ko → ja không cùng lọt kiểm vòng).
SELECT pg_advisory_xact_lock(hashtext('localization.locale'));

-- name: ListLocaleFallbacks :many
SELECT code, fallback_code, enabled FROM locale;

-- name: GetLocaleForUpdate :one
SELECT code, name, enabled, sort_order, fallback_code, version FROM locale WHERE code = $1 FOR UPDATE;

-- name: LocaleExists :one
SELECT EXISTS (SELECT 1 FROM locale WHERE code = $1);

-- name: InsertLocale :exec
INSERT INTO locale (code, name, enabled, sort_order, fallback_code, version) VALUES ($1, $2, $3, $4, $5, $6);

-- name: UpdateLocale :execrows
UPDATE locale SET name = $2, enabled = $3, sort_order = $4, fallback_code = $5, version = version + 1
WHERE code = $1 AND version = $6;

-- name: ListEnabledLocales :many
SELECT code, name, fallback_code FROM locale WHERE enabled ORDER BY sort_order, code;

-- name: ListAllLocales :many
SELECT code, name, enabled, sort_order, fallback_code, version FROM locale ORDER BY sort_order, code;

-- name: ListEnabledCurrencies :many
-- Tỷ giá hiện hành = dòng effective_at mới nhất không ở tương lai; tiền tệ chưa có tỷ giá (và VND, tiền gốc) trả NULL.
SELECT c.code::text AS code, c.name, c.symbol, c.minor_unit::integer AS minor_unit,
       rate.vnd_per_unit, rate.effective_at AS rate_effective_at
FROM currency c
LEFT JOIN exchange_rate rate ON rate.id = (
  SELECT latest.id FROM exchange_rate latest
  WHERE latest.currency_code = c.code AND latest.effective_at <= now()
  ORDER BY latest.effective_at DESC, latest.id DESC LIMIT 1)
WHERE c.enabled
ORDER BY c.sort_order, c.code;
