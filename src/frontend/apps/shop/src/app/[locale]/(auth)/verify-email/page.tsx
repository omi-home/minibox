import { localeAuthRoute } from "@/features/auth/components/auth-page";

const route = localeAuthRoute("verify-email");

/** Metadata trang `/<locale>/verify-email` (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = route.generateMetadata;

/** Trang xác thực `/<locale>/verify-email` cho ngôn ngữ khác `vi`; bản tiếng Việt ở `app/(vi)/(auth)/verify-email`. */
const Page = route.Page;

export default Page;
