import { ResetPasswordForm } from "../../auth-forms";
import { AuthPage, authMetadata } from "../../auth-page";

/** Metadata trang đặt lại mật khẩu (không lập chỉ mục, không gửi Referer kèm token). */
export const generateMetadata = () => authMetadata("auth.reset.title");

/**
 * Trang đặt mật khẩu mới từ link trong email (`?token=`).
 *
 * @param props - `searchParams.token` là token của link trong email.
 * @returns Trang đặt lại mật khẩu.
 */
const ResetPasswordPage = async ({ searchParams }: { searchParams: Promise<{ token?: string | string[] }> }) => {
  const { token } = await searchParams;
  return (
    <AuthPage title="auth.reset.title" description="auth.reset.description">
      <ResetPasswordForm token={typeof token === "string" ? token : undefined} />
    </AuthPage>
  );
};

export default ResetPasswordPage;
