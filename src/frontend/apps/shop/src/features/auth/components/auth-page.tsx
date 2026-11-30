import type { Metadata } from "next";
import { cookies } from "next/headers";
import { notFound, redirect } from "next/navigation";
import type { ReactNode } from "react";
import { signedIn } from "@/features/auth/services/identity";
import { authMessages, localization, THEME_COOKIE, themeOf } from "@/lib/i18n";
import { LINK_COOKIE, socialProviders, type SocialProvider, unsealLink } from "@/features/auth/services/oauth";
import { localePath } from "@/lib/seo";
import { SESSION_COOKIE, type Session, unsealSession } from "@/lib/session";
import { AUTH_TEXT, type AuthTextKey } from "./auth-copy";
import { AuthCard, type AuthStage, ForgotPasswordForm, LinkForm, LoginForm, MfaForm, RegisterForm, ResetPasswordForm, VerifyEmailForm } from "./auth-forms";
import { AuthTextProvider } from "./auth-text";

type Stage = AuthStage;
type Route = { title: AuthTextKey; description: AuthTextKey; stage: Stage; form: (token?: string, social?: SocialProvider[]) => ReactNode; pendingMfaOnly?: boolean; pendingLinkOnly?: boolean };

const login: Stage = { title: "auth.stage.login.title", lead: "auth.stage.login.lead", perks: 4 };
const recover: Stage = { title: "auth.stage.recover.title", lead: "auth.stage.recover.lead" };

/** Các trang xác thực theo đường dẫn (không tiền tố locale): tiêu đề, câu dẫn, sân khấu hộp in và form. */
const ROUTES = {
  "register": {
    title: "auth.register.title",
    description: "auth.register.description",
    stage: { title: "auth.stage.register.title", lead: "auth.stage.register.lead", perks: 0 },
    form: (_, social) => <RegisterForm social={social} />,
  },
  "login": { title: "auth.login.title", description: "auth.login.description", stage: login, form: (_, social) => <LoginForm social={social} /> },
  "login/link": { title: "auth.link.title", description: "auth.link.description", stage: login, form: () => <LinkForm />, pendingLinkOnly: true },
  "login/mfa": { title: "auth.mfa.title", description: "auth.mfa.description", stage: login, form: () => <MfaForm />, pendingMfaOnly: true },
  "verify-email": {
    title: "auth.verify.title",
    description: "auth.verify.description",
    stage: { title: "auth.stage.verify.title", lead: "auth.stage.verify.lead", perks: 0 },
    form: (token) => <VerifyEmailForm token={token} />,
  },
  "forgot-password": { title: "auth.forgot.title", description: "auth.forgot.description", stage: recover, form: () => <ForgotPasswordForm /> },
  "reset-password": { title: "auth.reset.title", description: "auth.reset.description", stage: recover, form: (token) => <ResetPasswordForm token={token} /> },
} satisfies Record<string, Route>;

/** Đường dẫn trang xác thực (không tiền tố locale). */
export type AuthSlug = keyof typeof ROUTES;

const route = (slug: string): Route => (Object.hasOwn(ROUTES, slug) ? ROUTES[slug as AuthSlug] : notFound());

/**
 * Locale của trang có tiền tố `/<locale>`: chỉ locale đang bật và khác `vi` (bản `vi` ở gốc), không thì 404.
 *
 * @param prefix - Tiền tố trên URL.
 * @returns Mã locale.
 */
export const prefixedLocale = async (prefix: string): Promise<string> => {
  const codes = (await localization().locales()).map((l) => l.code);
  if (prefix === "vi" || !codes.includes(prefix)) notFound();
  return prefix;
};

/**
 * Metadata của trang xác thực: không lập chỉ mục; `no-referrer` để token trong link email không lọt qua header Referer.
 *
 * @param slug - Đường dẫn trang.
 * @param locale - Locale của trang.
 * @returns Metadata.
 */
export const authMetadata = async (slug: string, locale: string): Promise<Metadata> => {
  const { title } = route(slug);
  return {
    title: `${(await authMessages(locale))[title] ?? AUTH_TEXT[title]} · Minibox`,
    robots: { index: false, follow: false },
    referrer: "no-referrer",
  };
};

/**
 * Phiên khách đọc từ cookie ở Server Component.
 *
 * @returns Phiên hoặc `undefined`.
 */
export const currentSession = async (): Promise<Session | undefined> => unsealSession((await cookies()).get(SESSION_COOKIE)?.value);

/**
 * Render trang xác thực ở server: nạp chuỗi `auth.*` của locale, lựa chọn giao diện và các ngôn ngữ đang bật; khách đã đăng
 * nhập đủ thì về trang chủ; trang nhập mã MFA chỉ vào được khi phiên đang chờ MFA; trang liên kết chỉ khi có yêu cầu liên kết còn hạn.
 *
 * @param props - `slug` là đường dẫn trang; `locale` theo URL; `token` lấy từ `?token=` của link trong email.
 * @returns Trang xác thực.
 */
export const AuthPage = async ({ slug, locale, token }: { slug: string; locale: string; token?: string }) => {
  const r = route(slug);
  const session = await currentSession();
  if (signedIn(session)) redirect(localePath(locale, "/"));
  if (r.pendingMfaOnly && !session?.mfaRequired) redirect(localePath(locale, "/login"));
  const [jar, messages, locales] = await Promise.all([cookies(), authMessages(locale), localization().locales()]);
  if (r.pendingLinkOnly && !unsealLink(jar.get(LINK_COOKIE)?.value)) redirect(localePath(locale, "/login?error=oauth_state"));
  return (
    <AuthTextProvider messages={messages} locale={locale}>
      <AuthCard
        title={r.title}
        description={r.description}
        stage={r.stage}
        preferences={{ theme: themeOf(jar.get(THEME_COOKIE)?.value), locales: locales.map(({ code, name }) => ({ code, name })) }}
      >
        {r.form(token, socialProviders())}
      </AuthCard>
    </AuthTextProvider>
  );
};

/** Tham số trang xác thực: `searchParams.token` là token của link trong email. */
export type AuthSearchParams = Promise<{ token?: string | string[] }>;

/**
 * Lấy token của link trong email từ `searchParams` (bỏ qua khi lặp tham số).
 *
 * @param searchParams - Tham số truy vấn của trang.
 * @returns Token hoặc `undefined`.
 */
export const tokenOf = async (searchParams: AuthSearchParams): Promise<string | undefined> => {
  const { token } = await searchParams;
  return typeof token === "string" ? token : undefined;
};
