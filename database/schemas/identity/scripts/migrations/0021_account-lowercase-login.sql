-- Email/username luôn lưu chữ thường (ứng dụng chuẩn hoá trước khi ghi; finding 173.47): DB chặn thêm để UNIQUE không bị lách
-- bằng biến thể hoa/thường do đường ghi khác (seed, migration, bug).
ALTER TABLE account
  ADD CONSTRAINT account_email_lower CHECK (email = lower(email)),
  ADD CONSTRAINT account_username_lower CHECK (username = lower(username));
