import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "../../auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("dang-nhap", "vi");

/**
 * Trang xác thực `/dang-nhap` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/dang-nhap` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const LoginPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="dang-nhap" locale="vi" token={await tokenOf(searchParams)} />;

export default LoginPage;
