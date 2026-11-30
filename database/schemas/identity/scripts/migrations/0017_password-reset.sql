-- Link đặt lại mật khẩu đang chờ (#512, spec §3.1): mỗi tài khoản tối đa một link, yêu cầu mới thì thay. Hết hạn sau 30 phút.
-- Chỉ lưu token_hash = SHA-256(token 256 bit của link). Đặt lại xong ứng dụng xoá dòng (dùng một lần).
CREATE TABLE password_reset (
  account_id  uuid        PRIMARY KEY REFERENCES account (id),
  token_hash  bytea       NOT NULL UNIQUE,
  expires_at  timestamptz NOT NULL
);
