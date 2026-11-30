"use client";
import { createContext, type ReactNode, useContext } from "react";
import { AUTH_TEXT, type AuthTextKey } from "./auth-copy";

export { AUTH_TEXT, type AuthTextKey } from "./auth-copy";

const Messages = createContext<Record<string, string>>({});

/**
 * Cung cấp chuỗi đã dịch cho {@link useAuthText}.
 *
 * @param props - `messages` là chuỗi `auth.*` đã xuất bản của locale trang (nạp ở server); `children` là phần dùng.
 * @returns Provider.
 */
export const AuthTextProvider = ({ messages, children }: { messages: Record<string, string>; children: ReactNode }) => (
  <Messages.Provider value={messages}>{children}</Messages.Provider>
);

/**
 * Hàm dịch cho màn xác thực: chuỗi đã xuất bản, thiếu thì bản tiếng Việt mặc định.
 *
 * @returns `t(key)`; `t.error(code)` đổi mã lỗi BFF thành câu cho người dùng (mã lạ thành câu lỗi chung).
 */
export const useAuthText = () => {
  const messages = useContext(Messages);
  const t = (key: AuthTextKey) => messages[key] ?? AUTH_TEXT[key];
  const error = (code: unknown) => {
    const key = `auth.error.${String(code)}`;
    return key in AUTH_TEXT ? t(key as AuthTextKey) : t("auth.error.unknown");
  };
  return Object.assign(t, { error });
};
