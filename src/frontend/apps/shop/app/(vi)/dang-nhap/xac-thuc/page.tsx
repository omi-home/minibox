import { redirect } from "next/navigation";
import { MfaForm } from "../../../auth-forms";
import { AuthPage, authMetadata, currentSession } from "../../../auth-page";

/** Metadata trang xác thực hai lớp (không lập chỉ mục). */
export const generateMetadata = () => authMetadata("auth.mfa.title");

/**
 * Bước nhập mã MFA khi đăng nhập; chỉ vào được khi phiên đang chờ MFA (vừa qua mật khẩu).
 *
 * @returns Trang nhập mã.
 */
const MfaPage = async () => {
  if (!(await currentSession())?.mfaRequired) redirect("/dang-nhap");
  return (
    <AuthPage title="auth.mfa.title" description="auth.mfa.description">
      <MfaForm />
    </AuthPage>
  );
};

export default MfaPage;
