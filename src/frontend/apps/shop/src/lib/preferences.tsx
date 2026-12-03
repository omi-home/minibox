import type { ThemeMode } from "@minibox/ui";
import GB from "country-flag-icons/react/3x2/GB";
import VN from "country-flag-icons/react/3x2/VN";
import type { ReactNode } from "react";

/** Cookie giao diện sáng/tối khách chọn (cùng tên với admin); không có thì theo hệ điều hành. */
export const THEME_COOKIE = "minibox_theme";

/** Cookie locale khách đã chọn; chỉ dùng để gợi ý đổi ngôn ngữ, không đổi nội dung của URL. */
export const LOCALE_COOKIE = "minibox_locale";

/** Cookie tiền tệ hiển thị (cùng tên với admin); giao dịch vẫn tính VND. */
export const CURRENCY_COOKIE = "minibox_currency";

/**
 * Tiền tệ hiển thị chọn được; phần tử đầu là mặc định.
 *
 * @remarks ponytail: danh sách cố định như admin; đọc từ localization `/currencies` (có tỷ giá) khi trang có giá quy đổi.
 */
export const CURRENCIES = [
  { value: "VND", hint: "₫" },
  { value: "USD", hint: "$" },
  { value: "EUR", hint: "€" },
] as const;

/** Cờ của locale có sẵn (trang trí); locale khác không có cờ. */
export const FLAGS: Record<string, ReactNode> = { vi: <VN title="" />, en: <GB title="" /> };

/**
 * Chuẩn hoá giá trị cookie giao diện.
 *
 * @param value - Giá trị cookie.
 * @returns `light`, `dark` hoặc `system` (giá trị lạ).
 */
export const themeOf = (value: string | undefined): ThemeMode => (value === "light" || value === "dark" ? value : "system");

/**
 * Chuẩn hoá giá trị cookie tiền tệ.
 *
 * @param value - Giá trị cookie.
 * @returns Mã tiền tệ trong {@link CURRENCIES}, giá trị lạ thì VND.
 */
export const currencyOf = (value: string | undefined): string => CURRENCIES.find((currency) => currency.value === value)?.value ?? "VND";

/**
 * Ghi một lựa chọn hiển thị vào cookie một năm (chạy ở trình duyệt).
 *
 * @param name - Tên cookie.
 * @param value - Giá trị.
 */
export const remember = (name: string, value: string) => {
  document.cookie = `${name}=${encodeURIComponent(value)}; Path=/; Max-Age=31536000; SameSite=Lax`;
};

/**
 * Giá trị cookie ở trình duyệt.
 *
 * @param name - Tên cookie.
 * @returns Giá trị (chưa giải mã); không có thì `undefined`.
 */
export const cookieValue = (name: string) => document.cookie.match(new RegExp(`(?:^|; )${name}=([^;]*)`))?.[1];

/** Sự kiện trên `window` báo khách vừa đổi tiền tệ hiển thị. */
const CURRENCY_EVENT = "minibox:currency";

/**
 * Ghi tiền tệ hiển thị vào cookie và báo các phần đang hiện giá (vd. giá quy đổi ở trang sản phẩm) đổi theo ngay.
 *
 * @param code - Mã tiền tệ.
 */
export const chooseCurrency = (code: string) => {
  remember(CURRENCY_COOKIE, code);
  window.dispatchEvent(new Event(CURRENCY_EVENT));
};

/**
 * Đăng ký nghe đổi tiền tệ hiển thị (cho `useSyncExternalStore`).
 *
 * @param listener - Hàm gọi khi đổi.
 * @returns Hàm huỷ đăng ký.
 */
export const subscribeCurrency = (listener: () => void) => {
  window.addEventListener(CURRENCY_EVENT, listener);
  return () => window.removeEventListener(CURRENCY_EVENT, listener);
};

/**
 * Áp giao diện ngay trên trang (đặt hoặc bỏ `data-theme` của `<html>`) và ghi cookie để lần tải sau không nháy màu.
 *
 * @param mode - Chế độ giao diện.
 */
export const applyTheme = (mode: ThemeMode) => {
  remember(THEME_COOKIE, mode);
  if (mode === "system") delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = mode;
};
