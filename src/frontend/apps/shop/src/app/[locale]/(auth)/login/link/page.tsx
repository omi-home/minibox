import { localeAuthRoute } from "@/features/auth/components/auth-page";

const route = localeAuthRoute("login/link");

/** Metadata trang `/<locale>/login/link` (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = route.generateMetadata;

/** Trang xác thực `/<locale>/login/link` cho ngôn ngữ khác `vi`; bản tiếng Việt ở `app/(vi)/(auth)/login/link`. */
const Page = route.Page;

export default Page;
