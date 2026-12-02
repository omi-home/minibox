-- Mã/link xác minh email đang chờ (#511, spec §3.4): mỗi tài khoản tối đa một cặp, gửi lại thì thay. Hết hạn sau 10 phút (CFG-21).
-- Chỉ lưu SHA-256: code_hash = SHA-256(account_id || ':' || mã 6 chữ số), token_hash = SHA-256(token 256 bit của link).
-- failed_attempts: nhập sai mã; tới 5 thì ứng dụng xoá dòng (phải gửi lại). Xác minh xong cũng xoá dòng.
CREATE TABLE email_verification (
  account_id      uuid        PRIMARY KEY REFERENCES account (id),
  code_hash       bytea       NOT NULL,
  token_hash      bytea       NOT NULL UNIQUE,
  expires_at      timestamptz NOT NULL,
  failed_attempts integer     NOT NULL DEFAULT 0
);
