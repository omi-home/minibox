import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "@/features/auth/components/auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("reset-password", "vi");

/**
 * Trang xác thực `/reset-password` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/reset-password` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const ResetPasswordPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="reset-password" locale="vi" token={await tokenOf(searchParams)} />;

export default ResetPasswordPage;
