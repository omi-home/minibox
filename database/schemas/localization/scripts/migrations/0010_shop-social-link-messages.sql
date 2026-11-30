-- Chuỗi trang liên kết Google/Facebook khi email đã có tài khoản trên shop (#516); vi + en, đã xuất bản. Không ghi đè bản đã sửa qua trang Bản dịch.
-- Bản tiếng Việt khớp mặc định trong apps/shop/app/auth-copy.ts (auth-copy.test.ts kiểm).
INSERT INTO ui_message (id, namespace, key, locale_code, draft_text, published_text, published_at) VALUES
  (uuidv7(), 'shop', 'auth.link.title', 'vi', 'Liên kết tài khoản', 'Liên kết tài khoản', now()),
  (uuidv7(), 'shop', 'auth.link.title', 'en', 'Link your account', 'Link your account', now()),
  (uuidv7(), 'shop', 'auth.link.description', 'vi', 'Email này đã có tài khoản Minibox. Xác minh bạn là chủ tài khoản để liên kết, lần sau chỉ cần một chạm.', 'Email này đã có tài khoản Minibox. Xác minh bạn là chủ tài khoản để liên kết, lần sau chỉ cần một chạm.', now()),
  (uuidv7(), 'shop', 'auth.link.description', 'en', 'This email already has a Minibox account. Confirm it is yours to link them, then sign in with one tap next time.', 'This email already has a Minibox account. Confirm it is yours to link them, then sign in with one tap next time.', now()),
  (uuidv7(), 'shop', 'auth.link.login', 'vi', 'Đăng nhập và liên kết', 'Đăng nhập và liên kết', now()),
  (uuidv7(), 'shop', 'auth.link.login', 'en', 'Sign in and link', 'Sign in and link', now()),
  (uuidv7(), 'shop', 'auth.link.sendCode', 'vi', 'Gửi mã qua email', 'Gửi mã qua email', now()),
  (uuidv7(), 'shop', 'auth.link.sendCode', 'en', 'Email me a code', 'Email me a code', now()),
  (uuidv7(), 'shop', 'auth.link.codeSent', 'vi', 'Đã gửi mã 6 số tới email của tài khoản. Mã có hiệu lực 10 phút.', 'Đã gửi mã 6 số tới email của tài khoản. Mã có hiệu lực 10 phút.', now()),
  (uuidv7(), 'shop', 'auth.link.codeSent', 'en', 'A 6-digit code is on its way to the account email. It is valid for 10 minutes.', 'A 6-digit code is on its way to the account email. It is valid for 10 minutes.', now()),
  (uuidv7(), 'shop', 'auth.link.code', 'vi', 'Mã xác minh', 'Mã xác minh', now()),
  (uuidv7(), 'shop', 'auth.link.code', 'en', 'Verification code', 'Verification code', now()),
  (uuidv7(), 'shop', 'auth.link.verify', 'vi', 'Xác minh và liên kết', 'Xác minh và liên kết', now()),
  (uuidv7(), 'shop', 'auth.link.verify', 'en', 'Verify and link', 'Verify and link', now()),
  (uuidv7(), 'shop', 'auth.link.resend', 'vi', 'Gửi lại mã', 'Gửi lại mã', now()),
  (uuidv7(), 'shop', 'auth.link.resend', 'en', 'Send a new code', 'Send a new code', now()),
  (uuidv7(), 'shop', 'auth.link.cancel', 'vi', 'Huỷ, quay lại đăng nhập', 'Huỷ, quay lại đăng nhập', now()),
  (uuidv7(), 'shop', 'auth.link.cancel', 'en', 'Cancel and go back to sign in', 'Cancel and go back to sign in', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.InvalidSocialLink', 'vi', 'Mã không đúng hoặc yêu cầu liên kết đã hết hạn. Hãy thử lại, hoặc bấm Google/Facebook lần nữa.', 'Mã không đúng hoặc yêu cầu liên kết đã hết hạn. Hãy thử lại, hoặc bấm Google/Facebook lần nữa.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.InvalidSocialLink', 'en', 'The code is wrong or the link request has expired. Try again, or tap Google/Facebook once more.', 'The code is wrong or the link request has expired. Try again, or tap Google/Facebook once more.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialLinkCodeThrottled', 'vi', 'Đã gửi mã nhiều lần. Bấm Google/Facebook lần nữa để bắt đầu lại.', 'Đã gửi mã nhiều lần. Bấm Google/Facebook lần nữa để bắt đầu lại.', now()),
  (uuidv7(), 'shop', 'auth.error.Identity.SocialLinkCodeThrottled', 'en', 'Too many codes sent. Tap Google/Facebook once more to start over.', 'Too many codes sent. Tap Google/Facebook once more to start over.', now())
ON CONFLICT (namespace, key, locale_code) DO NOTHING;
