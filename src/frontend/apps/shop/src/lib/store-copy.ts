/**
 * Chuỗi khung shop và trang chủ (namespace `shop`, key `shell.*`, `home.*`): bản tiếng Việt làm mặc định khi localization chưa có
 * key hoặc tạm lỗi. Bản xuất bản (vi, en) seed ở src/backend/services/localization/database/scripts/migrations/0013_shop-store-messages.sql,
 * sửa được ở trang Bản dịch của admin; `store-copy.test.ts` giữ bản vi của seed khớp bảng này.
 */
export const STORE_TEXT = {
  "shell.skip": "Bỏ qua tới nội dung",
  "shell.navigation": "Điều hướng chính",
  "shell.home": "Minibox, về trang chủ",
  "shell.cart": "Giỏ hàng, {count} sản phẩm",
  "shell.nav.home": "Trang chủ",
  "shell.nav.categories": "Danh mục",
  "shell.nav.collections": "Bộ sưu tập",
  "shell.nav.account": "Tài khoản",
  "shell.footer.tagline": "Đồ in 3D trong những chiếc hộp nhỏ.",
  "shell.footer.links": "Liên kết cửa hàng",
  "home.title": "Chào mừng đến Minibox",
  "home.tagline": "Đồ in 3D theo yêu cầu",
  "home.languages": "Ngôn ngữ",
  "home.cta": "Xem danh mục",
  "home.hero.image": "Hộp Minibox đặt trên bục trưng bày",
  "home.categories.title": "Danh mục",
  "home.categories.lead": "Mỗi hộp là một nhóm đồ in. Chọn hộp để xem bên trong.",
  "home.categories.children": "{count} nhóm nhỏ",
  "home.collections.title": "Bộ sưu tập",
  "home.collections.lead": "Đồ in gom theo chủ đề, mùa và dịp tặng.",
  "home.empty.title": "Kệ hàng đang được xếp",
  "home.empty.description": "Danh mục hiện ở đây ngay khi có sản phẩm đầu tiên. Bạn có thể tạo tài khoản để nhận tin.",
  "home.empty.action": "Tạo tài khoản",
  "home.error.title": "Chưa tải được danh mục",
  "home.error.description": "Hệ thống đang bận. Tải lại trang sau ít phút.",
  "home.error.retry": "Tải lại trang",
} as const;

/** Key chuỗi khung shop và trang chủ. */
export type StoreTextKey = keyof typeof STORE_TEXT;
