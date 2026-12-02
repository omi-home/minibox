-- Yêu cầu liên kết danh tính Google/Facebook chờ xác minh (#516, spec §3.3): provider trả email trùng tài khoản có sẵn nên không tự gộp;
-- chủ tài khoản đăng nhập lại tài khoản đó hoặc nhập mã gửi tới email của nó. Tối đa một yêu cầu mỗi tài khoản, hết hạn 10 phút;
-- chỉ lưu SHA-256 của link token và mã. Liên kết xong hoặc sai mã 5 lần thì ứng dụng xoá dòng.
CREATE TABLE external_link_request (
  account_id      uuid        PRIMARY KEY REFERENCES account (id),
  provider        text        NOT NULL CHECK (provider IN ('google', 'facebook')),
  subject         text        NOT NULL CHECK (length(subject) BETWEEN 1 AND 255),
  token_hash      bytea       NOT NULL UNIQUE,
  code_hash       bytea,
  expires_at      timestamptz NOT NULL,
  failed_attempts integer     NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
  codes_sent      integer     NOT NULL DEFAULT 0 CHECK (codes_sent >= 0)
);
