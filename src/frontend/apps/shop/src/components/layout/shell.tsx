import { fontVariables } from "@minibox/ui/fonts";
import type { Metadata, Viewport } from "next";
import { cookies } from "next/headers";
import type { ReactNode } from "react";
import { THEME_COOKIE, themeOf } from "@/lib/i18n";
import { siteUrl } from "@/lib/seo";
import "@/app/globals.css";

/** Viewport phủ cả tai thỏ/thanh home để component dùng env(safe-area-inset-*). */
export const viewport: Viewport = { width: "device-width", initialScale: 1, viewportFit: "cover" };

/**
 * Metadata mặc định của app cửa hàng cho khách; `metadataBase` để URL tương đối thành tuyệt đối.
 *
 * @returns Metadata dùng chung cho hai root layout.
 */
export const baseMetadata = (): Metadata => ({ title: "Minibox", metadataBase: new URL(siteUrl()) });

/**
 * Khung HTML chung của app shop, dùng bởi hai root layout: `(vi)` ở gốc và `[locale]` cho ngôn ngữ khác.
 *
 * @param props - `lang` là locale của trang cho `<html lang>`; `children` là nội dung trang.
 * @returns Khung HTML của trang.
 * @remarks ponytail: đọc cookie giao diện ở layout nên mọi trang render động; khi trang nội dung cần ISR thì chuyển sang script
 * đặt data-theme phía client (có nonce CSP).
 */
export const Shell = async ({ lang, children }: { lang: string; children: ReactNode }) => {
  const theme = themeOf((await cookies()).get(THEME_COOKIE)?.value);
  return (
    // data-theme theo cookie để không nháy màu; nút đổi giao diện và trang /design đổi lại phía client nên bỏ cảnh báo lệch khi hydrate.
    <html lang={lang} className={fontVariables} data-theme={theme === "system" ? undefined : theme} suppressHydrationWarning>
      <body>{children}</body>
    </html>
  );
};
