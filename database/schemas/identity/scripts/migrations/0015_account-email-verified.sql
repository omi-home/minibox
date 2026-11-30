-- Đăng ký khách (#510): tài khoản tạo mới chưa xác minh email (NULL); task xác minh email (#511) đặt mốc khi khách nhập đúng mã/link.
ALTER TABLE account ADD COLUMN email_verified_at timestamptz;
