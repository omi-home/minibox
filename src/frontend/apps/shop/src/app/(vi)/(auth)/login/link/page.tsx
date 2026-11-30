import { AuthPage, authMetadata } from "@/features/auth/components/auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("login/link", "vi");

/**
 * Trang liên kết Google/Facebook `/login/link` bản tiếng Việt ở gốc (khi email của provider đã có tài khoản); bản ngôn ngữ
 * khác ở `/<locale>/login/link` (app/[locale]/[...slug]).
 *
 * @returns Trang liên kết.
 */
const LinkPage = () => <AuthPage slug="login/link" locale="vi" />;

export default LinkPage;
