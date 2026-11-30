import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "@/features/auth/components/auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("verify-email", "vi");

/**
 * Trang xác thực `/verify-email` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/verify-email` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const VerifyEmailPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="verify-email" locale="vi" token={await tokenOf(searchParams)} />;

export default VerifyEmailPage;
