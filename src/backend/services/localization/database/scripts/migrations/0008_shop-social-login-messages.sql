-- Chuỗi nút và lỗi đăng nhập Google/Facebook trên shop (#515); vi + en, đã xuất bản. Không ghi đè bản đã sửa qua trang Bản dịch.
-- Bản tiếng Việt khớp mặc định trong apps/shop/app/auth-copy.ts (auth-copy.test.ts kiểm).
INSERT INTO ui_message (id, namespace, key, locale_code, draft_text, published_text, published_at) VALUES
  (uuidv7(), 'shop', 'auth.social.or', 'vi', 'hoặc', 'hoặc', now()),
  (uuidv7(), 'shop', 'auth.social.or', 'en', 'or', 'or', now()),
  (uuidv7(), 'shop', 'auth.social.google', 'vi', 'Tiếp tục với Google', 'Tiếp tục với Google', now()),
  (uuidv7(), 'shop', 'auth.social.google', 'en', 'Continue with Google', 'Continue with Google', now()),
  (uuidv7(), 'shop', 'auth.social.facebook', 'vi', 'Tiếp tục với Facebook', 'Tiếp tục với Facebook', now()),
  (uuidv7(), 'shop', 'auth.social.facebook', 'en', 'Continue with Facebook', 'Continue with Facebook', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialLoginFailed', 'vi', 'Đăng nhập qua Google/Facebook chưa thành công. Vui lòng thử lại.', 'Đăng nhập qua Google/Facebook chưa thành công. Vui lòng thử lại.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialLoginFailed', 'en', 'Signing in with Google/Facebook did not work. Please try again.', 'Signing in with Google/Facebook did not work. Please try again.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialEmailUnverified', 'vi', 'Tài khoản Google/Facebook này chưa có email đã xác minh. Hãy đăng ký bằng email và mật khẩu.', 'Tài khoản Google/Facebook này chưa có email đã xác minh. Hãy đăng ký bằng email và mật khẩu.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialEmailUnverified', 'en', 'This Google/Facebook account has no verified email. Please sign up with email and password.', 'This Google/Facebook account has no verified email. Please sign up with email and password.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialEmailTaken', 'vi', 'Email này đã có tài khoản Minibox. Hãy đăng nhập bằng email và mật khẩu.', 'Email này đã có tài khoản Minibox. Hãy đăng nhập bằng email và mật khẩu.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialEmailTaken', 'en', 'This email already has a Minibox account. Please sign in with your email and password.', 'This email already has a Minibox account. Please sign in with your email and password.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialProviderUnavailable', 'vi', 'Cách đăng nhập này đang tạm tắt. Hãy dùng email và mật khẩu.', 'Cách đăng nhập này đang tạm tắt. Hãy dùng email và mật khẩu.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialProviderUnavailable', 'en', 'This sign-in option is turned off for now. Please use email and password.', 'This sign-in option is turned off for now. Please use email and password.', now()),
  (uuidv7(), 'shop', 'auth.error.oauth_state', 'vi', 'Phiên đăng nhập đã hết hạn. Vui lòng thử lại.', 'Phiên đăng nhập đã hết hạn. Vui lòng thử lại.', now()),
  (uuidv7(), 'shop', 'auth.error.oauth_state', 'en', 'The sign-in attempt expired. Please try again.', 'The sign-in attempt expired. Please try again.', now()),
  (uuidv7(), 'shop', 'auth.error.oauth_denied', 'vi', 'Bạn chưa cho phép Minibox dùng tài khoản này. Vui lòng thử lại nếu muốn tiếp tục.', 'Bạn chưa cho phép Minibox dùng tài khoản này. Vui lòng thử lại nếu muốn tiếp tục.', now()),
  (uuidv7(), 'shop', 'auth.error.oauth_denied', 'en', 'You did not allow Minibox to use this account. Try again if you want to continue.', 'You did not allow Minibox to use this account. Try again if you want to continue.', now())
ON CONFLICT (namespace, key, locale_code) DO NOTHING;
