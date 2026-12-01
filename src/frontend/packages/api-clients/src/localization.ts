/** Locale mặc định (spec §6.6): trang `vi` ở gốc URL. */
export const DEFAULT_LOCALE = "vi";

/**
 * Tạo hàm dịch từ bảng chuỗi: thiếu key thì trả chính key; `{tên}` thay bằng giá trị tương ứng.
 *
 * @param messages - Bảng chuỗi của một namespace.
 * @returns Hàm dịch `t(key, values?)`.
 */
export function translator(messages: Record<string, string>): (key: string, values?: Record<string, string | number>) => string {
  return (key, values) => (messages[key] ?? key).replace(/\{(\w+)\}/g, (m, name: string) => (values && name in values ? String(values[name]) : m));
}
