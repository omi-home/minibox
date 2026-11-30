import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "../../auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("dat-lai-mat-khau", "vi");

/**
 * Trang xác thực `/dat-lai-mat-khau` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/dat-lai-mat-khau` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const ResetPasswordPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="dat-lai-mat-khau" locale="vi" token={await tokenOf(searchParams)} />;

export default ResetPasswordPage;
