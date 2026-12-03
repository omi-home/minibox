import type { ProductPage, Storefront } from "@/lib/bff";

/** Biến thể đang bán của trang sản phẩm. */
export type Variant = ProductPage["variants"][number];

/** Ảnh công khai của trang sản phẩm. */
export type ProductImage = ProductPage["images"][number];

/** Lựa chọn của khách: mã thuộc tính tạo biến thể → mã giá trị (thiếu = chưa chọn). */
export type Selection = Record<string, string>;

/**
 * Biến thể mua được: có giá và không hết hàng.
 *
 * @param variant - Biến thể.
 * @returns `true` nếu mua được.
 */
export const isPurchasable = (variant: Variant) => variant.price !== null && !variant.labels.includes("out_of_stock");

/** Lựa chọn ứng với một biến thể (mọi thuộc tính tạo biến thể của nhóm). */
const selectionOf = (page: ProductPage, variant: Variant): Selection =>
  Object.fromEntries(page.options.flatMap((option) => (variant.options[option.code] ? [[option.code, variant.options[option.code] as string]] : [])));

/**
 * Biến thể ứng với lựa chọn đầy đủ (mọi thuộc tính đã chọn); sản phẩm không có thuộc tính tạo biến thể thì là biến thể đầu.
 *
 * @param page - Trang sản phẩm.
 * @param selection - Lựa chọn hiện tại.
 * @returns Biến thể; chưa chọn đủ hoặc tổ hợp không có thì `undefined`.
 */
export const selectedVariant = (page: ProductPage, selection: Selection): Variant | undefined =>
  page.options.every((option) => selection[option.code])
    ? page.variants.find((variant) => page.options.every((option) => variant.options[option.code] === selection[option.code]))
    : undefined;

/**
 * Giá trị `value` của thuộc tính `code` chọn được không: còn biến thể mua được có giá trị đó (chọn xong thì {@link choose} tự khớp
 * các thuộc tính khác).
 *
 * @param page - Trang sản phẩm.
 * @param code - Mã thuộc tính.
 * @param value - Mã giá trị.
 * @returns `true` nếu chọn được.
 */
export const isValueSelectable = (page: ProductPage, code: string, value: string) =>
  page.variants.some((variant) => variant.options[code] === value && isPurchasable(variant));

/**
 * Lựa chọn sau khi khách chọn `value` cho `code`: biến thể mua được có giá trị đó, giữ được nhiều lựa chọn cũ nhất (khách không
 * bao giờ rơi vào tổ hợp không mua được).
 *
 * @param page - Trang sản phẩm.
 * @param selection - Lựa chọn hiện tại.
 * @param code - Mã thuộc tính vừa chọn.
 * @param value - Mã giá trị vừa chọn.
 * @returns Lựa chọn mới; không có biến thể mua được với giá trị đó thì chỉ đổi thuộc tính `code`.
 */
export const choose = (page: ProductPage, selection: Selection, code: string, value: string): Selection => {
  const kept = (variant: Variant) => page.options.filter((option) => selection[option.code] === variant.options[option.code]).length;
  const best = page.variants
    .filter((variant) => variant.options[code] === value && isPurchasable(variant))
    .reduce<Variant | undefined>((current, variant) => (current && kept(current) >= kept(variant) ? current : variant), undefined);
  return best ? selectionOf(page, best) : { ...selection, [code]: value };
};

/**
 * Lựa chọn ban đầu: biến thể mua được đầu tiên (khách mua ngay được); không có thì chưa chọn gì.
 *
 * @param page - Trang sản phẩm.
 * @returns Lựa chọn.
 */
export const initialSelection = (page: ProductPage): Selection => {
  const first = page.variants.find(isPurchasable);
  return first ? selectionOf(page, first) : {};
};

/**
 * Ảnh hiện cho biến thể: ảnh của chính biến thể trước, rồi ảnh chung; ảnh của biến thể khác bị ẩn.
 *
 * @param page - Trang sản phẩm.
 * @param variantId - Biến thể đang chọn (`undefined` = chưa chọn đủ: chỉ ảnh chung).
 * @returns Ảnh theo thứ tự hiển thị.
 */
export const imagesOf = (page: ProductPage, variantId: string | undefined): ProductImage[] => [
  ...page.images.filter((image) => variantId && image.variantId === variantId),
  ...page.images.filter((image) => image.variantId === null),
];

/**
 * Bản ảnh để hiện: webp hẹp nhất rộng ít nhất `width`, không có thì bản webp rộng nhất, không có webp thì bản đầu.
 *
 * @param renditions - Các bản theo chiều rộng tăng dần.
 * @param width - Chiều rộng cần (px).
 * @returns Bản ảnh; không có bản nào thì `undefined`.
 */
export const pickRendition = (renditions: ProductImage["renditions"], width: number) => {
  const webp = renditions.filter((rendition) => rendition.format === "webp");
  return webp.find((rendition) => rendition.width >= width) ?? webp.at(-1) ?? renditions[0];
};

/**
 * Đường dẫn từ danh mục gốc tới danh mục `id` trong cây cửa hàng.
 *
 * @param categories - Cây danh mục.
 * @param id - Danh mục của sản phẩm.
 * @returns Danh mục từ gốc tới `id`; không thấy thì rỗng.
 */
export const categoryTrail = (categories: Storefront["categories"], id: string): Storefront["categories"] => {
  for (const category of categories) {
    if (category.id === id) return [category];
    const below = categoryTrail(category.children, id);
    if (below.length > 0) return [category, ...below];
  }
  return [];
};
