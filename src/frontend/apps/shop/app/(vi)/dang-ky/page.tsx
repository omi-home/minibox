import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "../../auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("dang-ky", "vi");

/**
 * Trang xác thực `/dang-ky` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/dang-ky` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const RegisterPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="dang-ky" locale="vi" token={await tokenOf(searchParams)} />;

export default RegisterPage;
