import type { Metadata } from "next";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import type { ReactNode } from "react";
import { signedIn } from "../lib/identity";
import { authMessages } from "../lib/i18n";
import { SESSION_COOKIE, type Session, unsealSession } from "../lib/session";
import { AuthCard } from "./auth-forms";
import { AUTH_TEXT, type AuthTextKey } from "./auth-copy";
import { AuthTextProvider } from "./auth-text";

/**
 * Metadata của trang xác thực: không lập chỉ mục; `no-referrer` để token trong link email không lọt qua header Referer.
 *
 * @param title - Key chuỗi tiêu đề trang.
 * @returns Metadata.
 */
export const authMetadata = async (title: AuthTextKey): Promise<Metadata> => ({
  title: `${(await authMessages("vi"))[title] ?? AUTH_TEXT[title]} · Minibox`,
  robots: { index: false, follow: false },
  referrer: "no-referrer",
});

/**
 * Phiên khách đọc từ cookie ở Server Component.
 *
 * @returns Phiên hoặc `undefined`.
 */
export const currentSession = async (): Promise<Session | undefined> => unsealSession((await cookies()).get(SESSION_COOKIE)?.value);

/**
 * Khung trang xác thực ở server: nạp chuỗi `auth.*` (tiếng Việt, trang ở gốc), bọc {@link AuthCard}; khách đã đăng nhập đủ
 * thì về trang chủ.
 *
 * @param props - `title`, `description` là key chuỗi tiêu đề và câu dẫn; `children` là form.
 * @returns Trang xác thực.
 * @remarks ponytail: chỉ có bản `vi` ở gốc; thêm `/<locale>/…` khi khu tài khoản có route theo locale.
 */
export const AuthPage = async ({ title, description, children }: { title: AuthTextKey; description: AuthTextKey; children: ReactNode }) => {
  if (signedIn(await currentSession())) redirect("/");
  return (
    <AuthTextProvider messages={await authMessages("vi")}>
      <AuthCard title={title} description={description}>
        {children}
      </AuthCard>
    </AuthTextProvider>
  );
};
