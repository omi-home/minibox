"use client";
import { createContext, type ReactNode, useContext } from "react";
import { AUTH_TEXT, type AuthTextKey } from "./auth-copy";

export { AUTH_TEXT, type AuthTextKey } from "./auth-copy";

const Context = createContext<{ messages: Record<string, string>; locale: string }>({ messages: {}, locale: "vi" });

/**
 * Cung cấp chuỗi đã dịch và locale của trang cho {@link useAuthText}.
 *
 * @param props - `messages` là chuỗi `auth.*` đã xuất bản của locale trang (nạp ở server); `locale` là locale theo URL;
 * `children` là phần dùng.
 * @returns Provider.
 */
export const AuthTextProvider = ({ messages, locale, children }: { messages: Record<string, string>; locale: string; children: ReactNode }) => (
  <Context.Provider value={{ messages, locale }}>{children}</Context.Provider>
);

/**
 * Thêm tiền tố `/<locale>` cho đường dẫn trong site (spec §6.6: `vi` ở gốc), cùng quy tắc `localePath` ở lib/seo.ts (không
 * import để bundle client không kéo api-clients).
 *
 * @param locale - Locale của trang.
 * @param path - Đường dẫn bắt đầu bằng `/`.
 * @returns Đường dẫn theo locale.
 */
export const pathFor = (locale: string, path: string) => (locale === "vi" ? path : path === "/" ? `/${locale}` : `/${locale}${path}`);

/**
 * Hàm dịch cho màn xác thực: chuỗi đã xuất bản, thiếu thì bản tiếng Việt mặc định.
 *
 * @returns `t(key)`; `t.error(code)` đổi mã lỗi BFF thành câu cho người dùng (mã lạ thành câu lỗi chung); `t.path(p)` đường dẫn
 * theo locale của trang; `t.locale` là locale của trang.
 */
export const useAuthText = () => {
  const { messages, locale } = useContext(Context);
  const t = (key: AuthTextKey) => messages[key] ?? AUTH_TEXT[key];
  const error = (code: unknown) => {
    const key = `auth.error.${String(code)}`;
    return key in AUTH_TEXT ? t(key as AuthTextKey) : t("auth.error.unknown");
  };
  return Object.assign(t, { error, path: (p: string) => pathFor(locale, p), locale });
};
