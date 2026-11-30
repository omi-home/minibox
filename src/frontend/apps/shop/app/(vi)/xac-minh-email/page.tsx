import { VerifyEmailForm } from "../../auth-forms";
import { AuthPage, authMetadata } from "../../auth-page";

/** Metadata trang xác minh email (không lập chỉ mục, không gửi Referer kèm token). */
export const generateMetadata = () => authMetadata("auth.verify.title");

/**
 * Trang xác minh email: link trong email (`?token=`) hoặc nhập mã 6 số.
 *
 * @param props - `searchParams.token` là token của link trong email.
 * @returns Trang xác minh email.
 */
const VerifyEmailPage = async ({ searchParams }: { searchParams: Promise<{ token?: string | string[] }> }) => {
  const { token } = await searchParams;
  return (
    <AuthPage title="auth.verify.title" description="auth.verify.description">
      <VerifyEmailForm token={typeof token === "string" ? token : undefined} />
    </AuthPage>
  );
};

export default VerifyEmailPage;
