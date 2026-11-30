"use client";
import { createContext, type ReactNode, useContext } from "react";

/**
 * Chuỗi màn xác thực của khách (namespace `shop`, key `auth.*`): bản tiếng Việt làm mặc định khi localization chưa có key hoặc
 * tạm lỗi. Bản xuất bản (vi, en) seed ở database/schemas/localization/scripts/migrations/0007_shop-auth-messages.sql, sửa được ở
 * trang Bản dịch của admin; `auth-text.test.ts` giữ bản vi của seed khớp bảng này.
 */
export const AUTH_TEXT = {
  "auth.home": "Minibox, về trang chủ",
  "auth.register.title": "Tạo tài khoản",
  "auth.register.description": "Chỉ cần email và mật khẩu. Minibox gửi mã xác minh tới email của bạn.",
  "auth.register.email": "Email",
  "auth.register.username": "Tên đăng nhập (không bắt buộc)",
  "auth.register.usernameHint": "3 đến 50 ký tự gồm chữ, số, dấu chấm, gạch dưới hoặc gạch ngang.",
  "auth.register.password": "Mật khẩu",
  "auth.register.passwordHint": "Ít nhất 10 ký tự. Một cụm từ dễ nhớ vừa an toàn vừa dễ gõ.",
  "auth.register.submit": "Tạo tài khoản",
  "auth.register.haveAccount": "Đã có tài khoản?",
  "auth.register.login": "Đăng nhập",
  "auth.login.title": "Đăng nhập",
  "auth.login.description": "Chào bạn quay lại Minibox.",
  "auth.login.identifier": "Email hoặc tên đăng nhập",
  "auth.login.password": "Mật khẩu",
  "auth.login.forgot": "Quên mật khẩu?",
  "auth.login.submit": "Đăng nhập",
  "auth.login.noAccount": "Chưa có tài khoản?",
  "auth.login.register": "Tạo tài khoản",
  "auth.mfa.title": "Xác thực hai lớp",
  "auth.mfa.description": "Tài khoản đã bật xác thực hai lớp. Nhập mã để hoàn tất đăng nhập.",
  "auth.mfa.code": "Mã xác thực",
  "auth.mfa.codeHint": "6 chữ số trong ứng dụng xác thực, hoặc một mã khôi phục.",
  "auth.mfa.submit": "Xác minh",
  "auth.mfa.back": "Đăng nhập bằng tài khoản khác",
  "auth.verify.title": "Xác minh email",
  "auth.verify.description": "Nhập mã 6 số Minibox vừa gửi tới email của bạn. Mã có hiệu lực 10 phút.",
  "auth.verify.email": "Email",
  "auth.verify.code": "Mã xác minh",
  "auth.verify.submit": "Xác minh email",
  "auth.verify.resend": "Gửi lại mã",
  "auth.verify.resent": "Nếu email này đang chờ xác minh, mã mới đã được gửi. Kiểm tra cả hộp thư rác.",
  "auth.verify.checking": "Đang xác minh link trong email",
  "auth.verify.done": "Email đã được xác minh",
  "auth.verify.doneHint": "Bạn có thể đăng nhập bằng email và mật khẩu vừa tạo.",
  "auth.verify.login": "Đăng nhập",
  "auth.forgot.title": "Quên mật khẩu",
  "auth.forgot.description": "Nhập email đã đăng ký. Minibox gửi link đặt lại mật khẩu, có hiệu lực 30 phút.",
  "auth.forgot.email": "Email",
  "auth.forgot.submit": "Gửi link đặt lại",
  "auth.forgot.sent": "Đã gửi yêu cầu",
  "auth.forgot.sentHint": "Nếu email này có tài khoản, link đặt lại mật khẩu đã được gửi. Kiểm tra cả hộp thư rác.",
  "auth.forgot.back": "Quay lại đăng nhập",
  "auth.reset.title": "Đặt mật khẩu mới",
  "auth.reset.description": "Chọn mật khẩu mới. Mọi thiết bị đang đăng nhập tài khoản này sẽ bị đăng xuất.",
  "auth.reset.password": "Mật khẩu mới",
  "auth.reset.submit": "Đặt mật khẩu mới",
  "auth.reset.done": "Đã đặt mật khẩu mới",
  "auth.reset.doneHint": "Đăng nhập lại bằng mật khẩu vừa đặt.",
  "auth.reset.missing": "Link đặt lại chưa đầy đủ",
  "auth.reset.missingHint": "Mở lại link trong email, hoặc yêu cầu link mới.",
  "auth.reset.again": "Yêu cầu link mới",
  "auth.error.Identity.LoginRequired": "Nhập email để tạo tài khoản.",
  "auth.error.Identity.InvalidEmail": "Email chưa đúng định dạng, ví dụ ten@gmail.com.",
  "auth.error.Identity.InvalidUsername": "Tên đăng nhập gồm 3 đến 50 ký tự chữ, số, dấu chấm, gạch dưới hoặc gạch ngang, không phải số điện thoại.",
  "auth.error.Identity.PasswordTooShort": "Mật khẩu cần ít nhất 10 ký tự.",
  "auth.error.Identity.PasswordTooLong": "Mật khẩu tối đa 128 ký tự.",
  "auth.error.Identity.PasswordTooCommon": "Mật khẩu này quá phổ biến. Hãy chọn một cụm từ khác.",
  "auth.error.Identity.RegisterThrottled": "Đăng ký quá nhiều lần. Vui lòng thử lại sau ít phút.",
  "auth.error.Identity.InvalidCredentials": "Sai email/tên đăng nhập hoặc mật khẩu. Kiểm tra lại rồi thử lần nữa.",
  "auth.error.Identity.LoginThrottled": "Nhập sai nhiều lần. Vui lòng đợi ít phút rồi thử lại.",
  "auth.error.Identity.PhoneLoginDisabled": "Chưa hỗ trợ đăng nhập bằng số điện thoại. Hãy dùng email hoặc tên đăng nhập.",
  "auth.error.Identity.InvalidMfaCode": "Mã xác thực không đúng hoặc đã được dùng.",
  "auth.error.Identity.InvalidEmailVerification": "Mã xác minh không đúng hoặc đã hết hạn. Bấm “Gửi lại mã” để nhận mã mới.",
  "auth.error.Identity.EmailVerificationThrottled": "Đã gửi lại mã nhiều lần. Vui lòng đợi ít phút rồi thử lại.",
  "auth.error.Identity.InvalidPasswordReset": "Link đặt lại đã hết hạn hoặc đã được dùng. Hãy yêu cầu link mới.",
  "auth.error.Identity.PasswordResetThrottled": "Đã yêu cầu nhiều lần. Vui lòng đợi ít phút rồi thử lại.",
  "auth.error.unauthenticated": "Phiên đăng nhập đã hết. Vui lòng đăng nhập lại.",
  "auth.error.unknown": "Có lỗi xảy ra. Vui lòng thử lại.",
} as const;

/** Key chuỗi màn xác thực của khách. */
export type AuthTextKey = keyof typeof AUTH_TEXT;

const Messages = createContext<Record<string, string>>({});

/**
 * Cung cấp chuỗi đã dịch cho {@link useAuthText}.
 *
 * @param props - `messages` là chuỗi `auth.*` đã xuất bản của locale trang (nạp ở server); `children` là phần dùng.
 * @returns Provider.
 */
export const AuthTextProvider = ({ messages, children }: { messages: Record<string, string>; children: ReactNode }) => (
  <Messages.Provider value={messages}>{children}</Messages.Provider>
);

/**
 * Hàm dịch cho màn xác thực: chuỗi đã xuất bản, thiếu thì bản tiếng Việt mặc định.
 *
 * @returns `t(key)`; `t.error(code)` đổi mã lỗi BFF thành câu cho người dùng (mã lạ thành câu lỗi chung).
 */
export const useAuthText = () => {
  const messages = useContext(Messages);
  const t = (key: AuthTextKey) => messages[key] ?? AUTH_TEXT[key];
  const error = (code: unknown) => {
    const key = `auth.error.${String(code)}`;
    return key in AUTH_TEXT ? t(key as AuthTextKey) : t("auth.error.unknown");
  };
  return Object.assign(t, { error });
};
