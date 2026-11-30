import { createLocalizationClient, createMessagesCache, type MessagesCache, resolveLocale, translator } from "@minibox/api-clients";
import { cookies, headers } from "next/headers";

const codes = (list: { code: string }[]) => list.map((l) => l.code);

/** Cookie locale khách đã chọn; chỉ dùng để gợi ý đổi ngôn ngữ, không đổi nội dung của URL. */
export const LOCALE_COOKIE = "minibox_locale";

/** Cookie giao diện sáng/tối khách chọn (cùng tên với admin); không có thì theo hệ điều hành. */
export const THEME_COOKIE = "minibox_theme";

/**
 * Chuẩn hoá giá trị cookie giao diện.
 *
 * @param value - Giá trị cookie.
 * @returns `light`, `dark` hoặc `system` (giá trị lạ).
 */
export function themeOf(value: string | undefined): "system" | "light" | "dark" {
  return value === "light" || value === "dark" ? value : "system";
}

// Gắn vào globalThis: instrumentation.ts (consumer sự kiện) và route được bundle riêng nên biến module không dùng chung.
const shared = globalThis as { miniboxMessages?: MessagesCache };

/**
 * Cache chuỗi giao diện dùng chung trong tiến trình BFF, nạp từ `LOCALIZATION_URL` (mạng nội bộ).
 *
 * @returns Cache; consumer `localization.MessagesPublished` gọi `onMessagesPublished` để làm mới ngay, không chờ TTL.
 * @throws Error khi thiếu `LOCALIZATION_URL`.
 */
export function localization(): MessagesCache {
  if (shared.miniboxMessages) return shared.miniboxMessages;
  const base = process.env.LOCALIZATION_URL;
  if (!base) throw new Error("Thiếu LOCALIZATION_URL");
  // LOCALIZATION_CACHE_TTL_MS: e2e đặt 1 để thấy ngay ngôn ngữ/chuỗi vừa đổi (không có RabbitMQ báo xuất bản).
  const ttlMs = Number(process.env.LOCALIZATION_CACHE_TTL_MS) || undefined;
  return (shared.miniboxMessages = createMessagesCache(createLocalizationClient(base), { ttlMs }));
}

/**
 * Locale hiển thị của trang shop: chỉ theo URL (SEO §6.6: một URL một ngôn ngữ), không có tiền tố thì `vi`.
 *
 * @param urlLocale - Tiền tố `/<locale>/` của đường dẫn.
 * @returns Mã locale.
 */
export async function pageLocale(urlLocale?: string): Promise<string> {
  return urlLocale ? resolveLocale({ url: urlLocale }, codes(await localization().locales())) : "vi";
}

/**
 * Locale nên gợi ý cho khách (banner đổi ngôn ngữ): URL → cookie → `Accept-Language` → `vi`.
 *
 * @param urlLocale - Tiền tố `/<locale>/` của đường dẫn.
 * @returns Mã locale gợi ý; khác {@link pageLocale} thì hiện banner, không tự redirect.
 */
export async function suggestedLocale(urlLocale?: string): Promise<string> {
  const [jar, h] = await Promise.all([cookies(), headers()]);
  return resolveLocale(
    { url: urlLocale, cookie: jar.get(LOCALE_COOKIE)?.value, acceptLanguage: h.get("accept-language") ?? undefined },
    codes(await localization().locales()),
  );
}

/**
 * Chuỗi màn xác thực (`auth.*`, namespace `shop`) đã xuất bản của locale, để client dịch đăng ký, đăng nhập, xác minh email.
 *
 * @param locale - Locale của trang.
 * @returns Bảng key → chuỗi; key thiếu thì client dùng bản tiếng Việt mặc định; localization lỗi thì bảng rỗng.
 */
export async function authMessages(locale: string): Promise<Record<string, string>> {
  const all = await localization().messages(locale, "shop").catch(() => ({}) as Record<string, string>);
  return Object.fromEntries(Object.entries(all).filter(([key]) => key.startsWith("auth.")));
}

/**
 * Hàm dịch cho một namespace theo locale của trang.
 *
 * @param locale - Locale của trang ({@link pageLocale}).
 * @param namespace - Nhóm chuỗi, mặc định `shop`.
 * @returns `t(key, values?)`; thiếu chuỗi thì hiện key.
 */
export async function getTranslator(locale: string, namespace = "shop"): Promise<ReturnType<typeof translator>> {
  return translator(await localization().messages(locale, namespace));
}
