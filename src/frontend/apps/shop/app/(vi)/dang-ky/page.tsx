import { RegisterForm } from "../../auth-forms";
import { AuthPage, authMetadata } from "../../auth-page";

/** Metadata trang đăng ký (không lập chỉ mục). */
export const generateMetadata = () => authMetadata("auth.register.title");

/**
 * Trang đăng ký tài khoản khách.
 *
 * @returns Trang đăng ký.
 */
const RegisterPage = () => (
  <AuthPage title="auth.register.title" description="auth.register.description">
    <RegisterForm />
  </AuthPage>
);

export default RegisterPage;
