import { localeAuthRoute } from "@/features/auth/components/auth-page";

const route = localeAuthRoute("register");

/** Metadata trang `/<locale>/register` (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = route.generateMetadata;

/** Trang xác thực `/<locale>/register` cho ngôn ngữ khác `vi`; bản tiếng Việt ở `app/(vi)/(auth)/register`. */
const Page = route.Page;

export default Page;
