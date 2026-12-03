import type { Metadata } from "next";
import { AuthPage, type AuthSearchParams, authMetadata, prefixedLocale, tokenOf } from "@/features/auth/components/auth-page";

type Props = { params: Promise<{ locale: string; step: string }>; searchParams: AuthSearchParams };

/**
 * Metadata bước đăng nhập theo locale (như `app/[locale]/[...slug]/page.tsx`).
 *
 * @param props - `params.locale` là tiền tố locale, `params.step` là bước (`mfa`, `link`).
 * @returns Metadata.
 */
export const generateMetadata = async ({ params }: Props): Promise<Metadata> => {
  const { locale, step } = await params;
  return authMetadata(`login/${step}`, await prefixedLocale(locale));
};

/**
 * Bước đăng nhập `/<locale>/login/<bước>`: route riêng vì đường dẫn hai đoạn khớp trang danh mục `[section]/[slug]` trước
 * catch-all của trang xác thực; bước lạ thì 404.
 *
 * @param props - `params` gồm locale và bước; `searchParams.token` là token của link trong email.
 * @returns Trang xác thực.
 */
const LocaleLoginStepPage = async ({ params, searchParams }: Props) => {
  const { locale, step } = await params;
  return <AuthPage slug={`login/${step}`} locale={await prefixedLocale(locale)} token={await tokenOf(searchParams)} />;
};

export default LocaleLoginStepPage;
