import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "@/features/auth/components/auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("login", "vi");

/**
 * Trang xác thực `/login` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/login` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const LoginPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="login" locale="vi" token={await tokenOf(searchParams)} />;

export default LoginPage;
