import { Toaster } from "@minibox/ui";
import { fontVariables } from "@minibox/ui/fonts";
import type { Metadata, Viewport } from "next";
import { cookies } from "next/headers";
import { connection } from "next/server";
import type { ReactNode } from "react";
import { authMessages, requestLocale } from "@/lib/i18n";
import { THEME_COOKIE, themeOf } from "@/config/menu";
import "./globals.css";
import { AuthTextProvider } from "@/features/auth/components/auth-text";
import { StepUpProvider } from "@/features/auth/components/step-up";

/** Viewport phủ cả tai thỏ/thanh home để component dùng env(safe-area-inset-*). */
export const viewport: Viewport = { width: "device-width", initialScale: 1, viewportFit: "cover" };

/** Metadata mặc định của app quản trị cho nhân viên; chặn bot index. */
export const metadata: Metadata = {
  title: "Minibox Admin",
  robots: { index: false, follow: false },
};

/**
 * Layout gốc của app admin: khung HTML theo locale của request bao mọi trang, gắn biến font tự host.
 *
 * @param props - Thuộc tính layout; `children` là nội dung trang hiện tại.
 * @returns Khung HTML của trang.
 * @remarks Mọi trang render động để Next gắn nonce CSP của request (proxy.ts) vào script; trang tĩnh build sẵn không có nonce.
 */
const RootLayout = async ({ children }: { children: ReactNode }) => {
  await connection();
  const [theme, locale, messages] = [themeOf((await cookies()).get(THEME_COOKIE)?.value), await requestLocale(), await authMessages()];
  return (
    // data-theme theo cookie để không nháy màu; trang /design và nút đổi giao diện đổi lại phía client nên bỏ cảnh báo lệch khi hydrate.
    <html lang={locale} className={fontVariables} data-theme={theme === "system" ? undefined : theme} suppressHydrationWarning>
      <body>
        <AuthTextProvider messages={messages}>
          <StepUpProvider>{children}</StepUpProvider>
        </AuthTextProvider>
        <Toaster />
      </body>
    </html>
  );
};

export default RootLayout;
