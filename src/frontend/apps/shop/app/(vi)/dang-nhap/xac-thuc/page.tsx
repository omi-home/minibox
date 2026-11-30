import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "../../../auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("dang-nhap/xac-thuc", "vi");

/**
 * Trang xác thực `/dang-nhap/xac-thuc` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/dang-nhap/xac-thuc` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const MfaPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="dang-nhap/xac-thuc" locale="vi" token={await tokenOf(searchParams)} />;

export default MfaPage;
