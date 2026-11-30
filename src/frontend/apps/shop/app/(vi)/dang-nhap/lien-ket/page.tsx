import { AuthPage, authMetadata } from "../../../auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("dang-nhap/lien-ket", "vi");

/**
 * Trang liên kết Google/Facebook `/dang-nhap/lien-ket` bản tiếng Việt ở gốc (khi email của provider đã có tài khoản); bản ngôn ngữ
 * khác ở `/<locale>/dang-nhap/lien-ket` (app/[locale]/[...slug]).
 *
 * @returns Trang liên kết.
 */
const LinkPage = () => <AuthPage slug="dang-nhap/lien-ket" locale="vi" />;

export default LinkPage;
