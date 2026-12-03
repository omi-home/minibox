import { localeAuthRoute } from "@/features/auth/components/auth-page";

const route = localeAuthRoute("forgot-password");

/** Metadata trang `/<locale>/forgot-password` (không lập chỉ mục, không gửi Referer). */
export const generateMetadata = route.generateMetadata;

/** Trang xác thực `/<locale>/forgot-password` cho ngôn ngữ khác `vi`; bản tiếng Việt ở `app/(vi)/(auth)/forgot-password`. */
const Page = route.Page;

export default Page;
