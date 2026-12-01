import { translator } from "@minibox/api-clients";
import { cookies } from "next/headers";
import { THEME_COOKIE, themeOf } from "@/config/menu";
import { currentUi } from "./bff";

/**
 * Locale của request admin do bff-admin chọn: cookie → `Accept-Language` → `vi` (admin không có locale trên URL).
 *
 * @returns Mã locale.
 */
export async function requestLocale(): Promise<string> {
  return (await currentUi()).locale;
}

/**
 * Hàm dịch chuỗi namespace `admin` theo locale của request.
 *
 * @returns `t(key, values?)`; thiếu chuỗi thì hiện key.
 */
export async function getTranslator(): Promise<ReturnType<typeof translator>> {
  return translator((await currentUi()).messages);
}

/**
 * Lựa chọn hiển thị cho trang ngoài khung admin (đăng nhập, MFA): giao diện từ cookie, ngôn ngữ của request và các ngôn ngữ đang bật.
 *
 * @returns `theme`, `locale`, `locales` để truyền cho nút đổi giao diện và menu ngôn ngữ.
 */
export async function displayPreferences() {
  const [jar, ui] = await Promise.all([cookies(), currentUi()]);
  return { theme: themeOf(jar.get(THEME_COOKIE)?.value), locale: ui.locale, locales: ui.locales };
}

/**
 * Chuỗi màn xác thực (`auth.*`) đã xuất bản của ngôn ngữ request, để client dịch đăng nhập, MFA và xác thực lại.
 *
 * @returns Bảng key → chuỗi; key thiếu thì client dùng bản tiếng Việt mặc định.
 */
export async function authMessages(): Promise<Record<string, string>> {
  return Object.fromEntries(Object.entries((await currentUi()).messages).filter(([key]) => key.startsWith("auth.")));
}
