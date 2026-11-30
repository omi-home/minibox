import { ForgotPasswordForm } from "../../auth-forms";
import { AuthPage, authMetadata } from "../../auth-page";

/** Metadata trang quên mật khẩu (không lập chỉ mục). */
export const generateMetadata = () => authMetadata("auth.forgot.title");

/**
 * Trang quên mật khẩu: gửi link đặt lại qua email.
 *
 * @returns Trang quên mật khẩu.
 */
const ForgotPasswordPage = () => (
  <AuthPage title="auth.forgot.title" description="auth.forgot.description">
    <ForgotPasswordForm />
  </AuthPage>
);

export default ForgotPasswordPage;
