import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "@/features/auth/components/auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("forgot-password", "vi");

/**
 * Trang xác thực `/forgot-password` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/forgot-password` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const ForgotPasswordPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="forgot-password" locale="vi" token={await tokenOf(searchParams)} />;

export default ForgotPasswordPage;
