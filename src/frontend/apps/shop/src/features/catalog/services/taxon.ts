import type { SearchQuery, Storefront } from "@/lib/bff";

/** Loại trang danh sách theo taxon. */
export type TaxonKind = "category" | "collection";

/** Một danh mục hoặc bộ sưu tập công khai (bản dịch theo locale của trang, `locale` khác là fallback). */
export type Taxon = Storefront["collections"][number];

/** Danh mục (có danh mục con). */
export type Category = Storefront["categories"][number];

/** Cách sắp xếp chọn được (cùng thứ tự với catalog). */
export const SORTS = ["relevance", "newest", "bestseller", "rating", "price_asc", "price_desc"] as const;

/** Cách sắp xếp. */
export type Sort = (typeof SORTS)[number];

/** Bộ lọc khách chọn trên trang danh sách; vắng = không lọc. */
export type Filters = {
  /** Cách sắp xếp; vắng = phù hợp nhất. */
  sort?: Sort;
  /** Giá thấp nhất (VND). */
  minPrice?: number;
  /** Giá cao nhất (VND). */
  maxPrice?: number;
  /** Chỉ hàng có sẵn để giao. */
  inStock?: boolean;
  /** Chỉ hàng in theo đơn. */
  needsPrint?: boolean;
  /** Chỉ sản phẩm kèm file in 3D. */
  hasFile?: boolean;
  /** Danh mục trong bộ sưu tập (trang bộ sưu tập). */
  categoryId?: string;
};

/** Điều kiện cố định của trang: danh mục (gồm danh mục con) hoặc bộ sưu tập. */
export type TaxonScope = { categoryId: string } | { taxonId: string };

/**
 * Tìm danh mục (mọi cấp của cây) hoặc bộ sưu tập theo slug hiện hành trong dữ liệu cửa hàng của locale.
 *
 * @param storefront - Cây danh mục và bộ sưu tập công khai của locale.
 * @param kind - Loại trang.
 * @param slug - Slug trên URL.
 * @returns Taxon kèm các danh mục cha từ gốc (`trail`, rỗng với bộ sưu tập); không có thì `null`.
 */
export function findTaxon(storefront: Storefront, kind: TaxonKind, slug: string): { taxon: Taxon & Partial<Pick<Category, "children">>; trail: Taxon[] } | null {
  if (kind === "collection") {
    const taxon = storefront.collections.find((collection) => collection.slug === slug);
    return taxon ? { taxon, trail: [] } : null;
  }
  const walk = (nodes: Category[], trail: Taxon[]): { taxon: Category; trail: Taxon[] } | null => {
    for (const node of nodes) {
      if (node.slug === slug) return { taxon: node, trail };
      const found = walk(node.children, [...trail, node]);
      if (found) return found;
    }
    return null;
  };
  return walk(storefront.categories, []);
}

const flags = ["inStock", "needsPrint", "hasFile"] as const;
const prices = ["minPrice", "maxPrice"] as const;

/**
 * Đọc bộ lọc từ query của URL (link chia sẻ được); giá trị sai bị bỏ qua.
 *
 * @param query - Query của trang.
 * @returns Bộ lọc hợp lệ.
 */
export function parseFilters(query: URLSearchParams): Filters {
  const filters: Filters = {};
  const sort = query.get("sort");
  if (SORTS.includes(sort as Sort)) filters.sort = sort as Sort;
  for (const key of prices) {
    const value = query.get(key);
    if (value !== null && /^\d{1,13}$/.test(value)) filters[key] = Number(value);
  }
  for (const key of flags) if (query.get(key) === "true") filters[key] = true;
  const categoryId = query.get("categoryId");
  if (categoryId) filters.categoryId = categoryId;
  return filters;
}

/**
 * Ghi bộ lọc thành query của URL, chỉ phần đã đặt, thứ tự cố định.
 *
 * @param filters - Bộ lọc.
 * @returns Query không có `?`; rỗng khi không lọc.
 */
export function serializeFilters(filters: Filters): string {
  const query = new URLSearchParams();
  if (filters.sort) query.set("sort", filters.sort);
  for (const key of prices) if (filters[key] !== undefined) query.set(key, String(filters[key]));
  for (const key of flags) if (filters[key]) query.set(key, "true");
  if (filters.categoryId) query.set("categoryId", filters.categoryId);
  return query.toString();
}

/**
 * Số bộ lọc đang bật (khoảng giá tính một, sắp xếp không tính).
 *
 * @param filters - Bộ lọc.
 * @returns Số bộ lọc.
 */
export function activeFilterCount(filters: Filters): number {
  const price = filters.minPrice !== undefined || filters.maxPrice !== undefined ? 1 : 0;
  return price + flags.filter((key) => filters[key]).length + (filters.categoryId ? 1 : 0);
}

/**
 * Tham số `GET /api/search` của bff-shop cho trang: điều kiện của trang thắng bộ lọc (trang danh mục không lọc lại danh mục).
 *
 * @param locale - Locale của trang (`vi` thì bỏ trống như các API khác của bff-shop).
 * @param scope - Điều kiện cố định của trang.
 * @param filters - Bộ lọc khách chọn.
 * @returns Tham số gửi bff-shop.
 */
export function searchQuery(locale: string, scope: TaxonScope, filters: Filters): SearchQuery {
  return { ...(locale === "vi" ? {} : { locale }), ...filters, ...scope };
}
