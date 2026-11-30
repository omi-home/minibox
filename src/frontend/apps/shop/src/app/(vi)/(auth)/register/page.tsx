import { AuthPage, type AuthSearchParams, authMetadata, tokenOf } from "@/features/auth/components/auth-page";

/** Metadata bản tiếng Việt của trang (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = () => authMetadata("register", "vi");

/**
 * Trang xác thực `/register` bản tiếng Việt ở gốc; bản ngôn ngữ khác ở `/<locale>/register` (app/[locale]/[...slug]).
 *
 * @param props - `searchParams.token` là token của link trong email (nếu có).
 * @returns Trang xác thực.
 */
const RegisterPage = async ({ searchParams }: { searchParams: AuthSearchParams }) => <AuthPage slug="register" locale="vi" token={await tokenOf(searchParams)} />;

export default RegisterPage;
