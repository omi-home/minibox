import { localeAuthRoute } from "@/features/auth/components/auth-page";

const route = localeAuthRoute("reset-password");

/** Metadata trang `/<locale>/reset-password` (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = route.generateMetadata;

/** Trang xác thực `/<locale>/reset-password` cho ngôn ngữ khác `vi`; bản tiếng Việt ở `app/(vi)/(auth)/reset-password`. */
const Page = route.Page;

export default Page;
