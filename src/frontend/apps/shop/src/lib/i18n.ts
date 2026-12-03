import { translator } from "@minibox/api-clients";
import { currentUi } from "./bff";
import { STORE_TEXT, type StoreTextKey } from "./store-copy";

export { LOCALE_COOKIE, THEME_COOKIE, themeOf } from "./preferences";

/**
 * Các locale đang bật theo thứ tự của localization (bff-shop cache).
 *
 * @returns Mã và tên locale; BFF lỗi thì chỉ `vi`.
 */
export async function locales(): Promise<{ code: string; name: string }[]> {
  return (await currentUi()).locales;
}

/**
 * Locale hiển thị của trang shop: chỉ theo URL (SEO §6.6: một URL một ngôn ngữ), tiền tố chưa bật hoặc không có thì `vi`.
 *
 * @param urlLocale - Tiền tố `/<locale>/` của đường dẫn.
 * @returns Mã locale.
 */
export async function pageLocale(urlLocale?: string): Promise<string> {
  return urlLocale ? (await currentUi(urlLocale)).locale : "vi";
}

/**
 * Chuỗi màn xác thực (`auth.*`, namespace `shop`) đã xuất bản của locale, để client dịch đăng ký, đăng nhập, xác minh email.
 *
 * @param locale - Locale của trang.
 * @returns Bảng key → chuỗi; key thiếu thì client dùng bản tiếng Việt mặc định.
 */
export async function authMessages(locale: string): Promise<Record<string, string>> {
  const { messages } = await currentUi(locale === "vi" ? undefined : locale);
  return Object.fromEntries(Object.entries(messages).filter(([key]) => key.startsWith("auth.")));
}

/**
 * Hàm dịch chuỗi khung shop và trang chủ (namespace `shop`) theo locale của trang.
 *
 * @param locale - Locale của trang ({@link pageLocale}).
 * @returns `t(key, values?)`; localization thiếu key thì dùng bản tiếng Việt trong {@link STORE_TEXT}.
 */
export async function getTranslator(locale: string): Promise<(key: StoreTextKey, values?: Record<string, string | number>) => string> {
  return translator({ ...STORE_TEXT, ...(await currentUi(locale === "vi" ? undefined : locale)).messages });
}
