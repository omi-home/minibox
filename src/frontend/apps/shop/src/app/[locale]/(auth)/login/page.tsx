import { localeAuthRoute } from "@/features/auth/components/auth-page";

const route = localeAuthRoute("login");

/** Metadata trang `/<locale>/login` (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = route.generateMetadata;

/** Trang xác thực `/<locale>/login` cho ngôn ngữ khác `vi`; bản tiếng Việt ở `app/(vi)/(auth)/login`. */
const Page = route.Page;

export default Page;
