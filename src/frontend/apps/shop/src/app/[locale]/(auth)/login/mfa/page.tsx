import { localeAuthRoute } from "@/features/auth/components/auth-page";

const route = localeAuthRoute("login/mfa");

/** Metadata trang `/<locale>/login/mfa` (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = route.generateMetadata;

/** Trang xác thực `/<locale>/login/mfa` cho ngôn ngữ khác `vi`; bản tiếng Việt ở `app/(vi)/(auth)/login/mfa`. */
const Page = route.Page;

export default Page;
