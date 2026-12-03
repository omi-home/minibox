/**
 * Thông tin pháp lý của cửa hàng hiện dưới logo và slogan ở footer (Nghị định 52/2013, 85/2021 về thương mại điện tử).
 *
 * @remarks Điền sau khi đăng ký hộ kinh doanh và thông báo website với Bộ Công Thương:
 * - `license`: số giấy chứng nhận đăng ký hộ kinh doanh.
 * - `ministryNotice`: biểu tượng "Đã thông báo Bộ Công Thương" và link hồ sơ do online.gov.vn cấp riêng cho website khi hồ sơ
 *   "Đã xác nhận" (gửi qua email kèm mã nhúng HTML). Đặt file biểu tượng vào `public/brand/` rồi điền `badge` và `url`; footer
 *   hiện biểu tượng có link tới hồ sơ. Chưa có thì hiện nhãn chữ giữ chỗ. Phải điền đủ trước khi mở bán.
 */
export const BUSINESS: {
  license: string;
  ministryNotice?: { badge: { src: string; width: number; height: number }; url: string };
} = {
  license: "XXX",
};
