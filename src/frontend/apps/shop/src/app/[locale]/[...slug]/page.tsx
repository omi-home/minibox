import type { Metadata } from "next";
import { AuthPage, type AuthSearchParams, authMetadata, prefixedLocale, tokenOf } from "@/features/auth/components/auth-page";

type Props = { params: Promise<{ locale: string; slug: string[] }>; searchParams: AuthSearchParams };

/**
 * Metadata trang xác thực theo locale (không lập chỉ mục, không gửi Referer).
 *
 * @param props - `params.locale` là tiền tố locale, `params.slug` là đường dẫn trang.
 * @returns Metadata.
 */
export const generateMetadata = async ({ params }: Props): Promise<Metadata> => {
  const { locale, slug } = await params;
  return authMetadata(slug.join("/"), await prefixedLocale(locale));
};

/**
 * Trang xác thực `/<locale>/<trang>` cho ngôn ngữ khác `vi`; đường dẫn lạ hoặc locale chưa bật thì 404.
 *
 * @param props - `params` gồm locale và đường dẫn; `searchParams.token` là token của link trong email.
 * @returns Trang xác thực.
 */
const LocaleAuthPage = async ({ params, searchParams }: Props) => {
  const { locale, slug } = await params;
  return <AuthPage slug={slug.join("/")} locale={await prefixedLocale(locale)} token={await tokenOf(searchParams)} />;
};

export default LocaleAuthPage;
