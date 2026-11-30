-- Mã/link xác minh email đang chờ (spec §3.4): tối đa một cặp mỗi tài khoản, hết hạn 10 phút (CFG-21); chỉ lưu SHA-256.
-- failed_attempts tới 5 thì ứng dụng xoá dòng; xác minh xong cũng xoá.
CREATE TABLE email_verification (
  account_id      uuid        PRIMARY KEY REFERENCES account (id),
  code_hash       bytea       NOT NULL,
  token_hash      bytea       NOT NULL UNIQUE,
  expires_at      timestamptz NOT NULL,
  failed_attempts integer     NOT NULL DEFAULT 0
);
