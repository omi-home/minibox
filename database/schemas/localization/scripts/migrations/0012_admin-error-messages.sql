-- #606: thông báo lỗi của app admin do bff-admin (Go) dịch theo key error.<mã lỗi> (namespace admin) thay vì Next ánh xạ
-- auth.error.<mã>. Đổi key giữ nguyên bản dịch (kể cả bản đã sửa qua trang Bản dịch). auth.error.unknown ở lại: giao diện dùng
-- khi lỗi không có câu (500, mất mạng). Namespace shop giữ auth.error.* tới bff-shop.
UPDATE ui_message SET key = 'error.' || substr(key, length('auth.error.') + 1)
WHERE namespace = 'admin' AND key LIKE 'auth.error.%' AND key <> 'auth.error.unknown';

-- Lỗi của chính BFF và lỗi chung (vi + en, đã xuất bản); không ghi đè bản đã có.
INSERT INTO ui_message (id, namespace, key, locale_code, draft_text, published_text, published_at) VALUES
  (uuidv7(), 'admin', 'error.bad_origin', 'vi', 'Yêu cầu không đến từ trang quản trị. Tải lại trang rồi thử lại.', 'Yêu cầu không đến từ trang quản trị. Tải lại trang rồi thử lại.', now()),
  (uuidv7(), 'admin', 'error.bad_origin', 'en', 'This request did not come from the admin site. Reload the page and try again.', 'This request did not come from the admin site. Reload the page and try again.', now()),
  (uuidv7(), 'admin', 'error.request.invalid', 'vi', 'Dữ liệu gửi lên không hợp lệ. Kiểm tra lại rồi thử lần nữa.', 'Dữ liệu gửi lên không hợp lệ. Kiểm tra lại rồi thử lần nữa.', now()),
  (uuidv7(), 'admin', 'error.request.invalid', 'en', 'The submitted data is not valid. Check it and try again.', 'The submitted data is not valid. Check it and try again.', now()),
  (uuidv7(), 'admin', 'error.auth.forbidden', 'vi', 'Tài khoản của bạn chưa có quyền thao tác này.', 'Tài khoản của bạn chưa có quyền thao tác này.', now()),
  (uuidv7(), 'admin', 'error.auth.forbidden', 'en', 'Your account is not allowed to do this.', 'Your account is not allowed to do this.', now()),
  (uuidv7(), 'admin', 'error.step_up_required', 'vi', 'Thao tác này cần xác thực hai lớp gần đây.', 'Thao tác này cần xác thực hai lớp gần đây.', now()),
  (uuidv7(), 'admin', 'error.step_up_required', 'en', 'This action needs a recent two-factor check.', 'This action needs a recent two-factor check.', now())
ON CONFLICT DO NOTHING;
