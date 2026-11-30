import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "@/features/auth/components/auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("login/mfa", "vi");

/**
 * Trang xác thực `/login/mfa` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/login/mfa` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const MfaPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="login/mfa" locale="vi" token={await tokenOf(searchParams)} />;

export default MfaPage;
