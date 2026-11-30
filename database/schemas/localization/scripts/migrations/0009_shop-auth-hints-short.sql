-- Rút gọn gợi ý dưới ô tên đăng nhập và mật khẩu trên shop (#515). Chỉ đổi dòng còn đúng chữ cũ (chưa ai sửa qua trang Bản dịch).
-- Bản tiếng Việt khớp mặc định trong apps/shop/app/auth-copy.ts (auth-copy.test.ts áp các dòng này lên seed 0007/0008 rồi kiểm).
UPDATE ui_message m SET draft_text = v.new_text, published_text = v.new_text, published_at = now()
FROM (VALUES
  ('auth.register.usernameHint', 'vi', '3 đến 50 ký tự gồm chữ, số, dấu chấm, gạch dưới hoặc gạch ngang.', '3 đến 50 ký tự: chữ, số, dấu chấm, gạch dưới, gạch ngang.'),
  ('auth.register.usernameHint', 'en', '3 to 50 characters: letters, numbers, dots, underscores or hyphens.', '3 to 50 characters: letters, numbers, . _ -'),
  ('auth.register.passwordHint', 'vi', 'Ít nhất 10 ký tự. Một cụm từ dễ nhớ vừa an toàn vừa dễ gõ.', 'Ít nhất 10 ký tự.'),
  ('auth.register.passwordHint', 'en', 'At least 10 characters. A memorable phrase is both safe and easy to type.', 'At least 10 characters.')
) AS v (key, locale_code, old_text, new_text)
WHERE m.namespace = 'shop' AND m.key = v.key AND m.locale_code = v.locale_code AND m.published_text = v.old_text AND m.draft_text = v.old_text;
