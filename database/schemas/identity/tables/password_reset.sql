-- Link đặt lại mật khẩu đang chờ (spec §3.1): tối đa một link mỗi tài khoản, hết hạn 30 phút; chỉ lưu SHA-256 token.
-- Đặt lại xong ứng dụng xoá dòng (dùng một lần).
CREATE TABLE password_reset (
  account_id  uuid        PRIMARY KEY REFERENCES account (id),
  token_hash  bytea       NOT NULL UNIQUE,
  expires_at  timestamptz NOT NULL
);
