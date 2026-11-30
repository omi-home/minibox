import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "../../auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("quen-mat-khau", "vi");

/**
 * Trang xác thực `/quen-mat-khau` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/quen-mat-khau` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const ForgotPasswordPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="quen-mat-khau" locale="vi" token={await tokenOf(searchParams)} />;

export default ForgotPasswordPage;
