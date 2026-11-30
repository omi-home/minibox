import { LoginForm } from "../../auth-forms";
import { AuthPage, authMetadata } from "../../auth-page";

/** Metadata trang đăng nhập (không lập chỉ mục). */
export const generateMetadata = () => authMetadata("auth.login.title");

/**
 * Trang đăng nhập của khách (bước mật khẩu).
 *
 * @returns Trang đăng nhập.
 */
const LoginPage = () => (
  <AuthPage title="auth.login.title" description="auth.login.description">
    <LoginForm />
  </AuthPage>
);

export default LoginPage;
