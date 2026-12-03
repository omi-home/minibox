import { fontVariables } from "@minibox/ui/fonts";
import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { THEME_COOKIE } from "@/lib/i18n";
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
 * Script chạy đồng bộ trước lần vẽ đầu: đặt `data-theme` của `<html>` theo cookie giao diện (sáng/tối; không có thì theo hệ điều
 * hành), để trang ISR (cùng HTML cho mọi khách) không nháy màu. Nội dung cố định, không chứa dữ liệu của khách.
 *
 * @remarks CSP (spec §6.6) cho phép script này bằng hash SHA-256 của nội dung, không dùng nonce (nonce buộc render động).
 */
export const THEME_SCRIPT = `(function(){try{var m=document.cookie.match(/(?:^|; )${THEME_COOKIE}=(light|dark)(?:;|$)/);if(m)document.documentElement.dataset.theme=m[1]}catch(e){}})()`;

/**
 * Khung HTML chung của app shop, dùng bởi hai root layout: `(vi)` ở gốc và `[locale]` cho ngôn ngữ khác. Không đọc cookie hay phiên
 * nên trang danh mục/bộ sưu tập dựng tĩnh được (ISR); giao diện đặt bằng {@link THEME_SCRIPT}.
 *
 * @param props - `lang` là locale của trang cho `<html lang>`; `children` là nội dung trang.
 * @returns Khung HTML của trang.
 */
export const Shell = ({ lang, children }: { lang: string; children: ReactNode }) => (
  // Script và nút đổi giao diện đặt data-theme phía client nên bỏ cảnh báo lệch khi hydrate.
  <html lang={lang} className={fontVariables} suppressHydrationWarning>
    {/* eslint-disable-next-line @next/next/no-head-element -- luật của Pages Router; root layout App Router tự viết <head> */}
    <head>
      <script dangerouslySetInnerHTML={{ __html: THEME_SCRIPT }} />
    </head>
    <body>{children}</body>
  </html>
);
