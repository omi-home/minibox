import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "../../auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("xac-minh-email", "vi");

/**
 * Trang xác thực `/xac-minh-email` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/xac-minh-email` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const VerifyEmailPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="xac-minh-email" locale="vi" token={await tokenOf(searchParams)} />;

export default VerifyEmailPage;
