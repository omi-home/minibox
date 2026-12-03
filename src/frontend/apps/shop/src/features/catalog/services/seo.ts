import { cache } from "react";
import { publicSlugs } from "@/lib/bff";
import { getTranslator, locales } from "@/lib/i18n";
import type { LocalizedPaths } from "@/lib/seo";

/** Loại trang catalog có slug dịch theo locale. */
export type CatalogKind = "product" | "category" | "collection";

const SECTION_KEY = { product: "route.product", category: "route.category", collection: "route.collection" } as const;

/**
 * Tiền tố mục của một loại trang ở từng locale đang bật (chuỗi `route.*` của localization).
 *
 * @returns `{ <locale>: <tiền tố> }`; locale đã tắt không có mặt.
 */
const sectionsOf = cache(async (kind: CatalogKind): Promise<Record<string, string>> => {
  const enabled = await locales();
  return Object.fromEntries(await Promise.all(enabled.map(async ({ code }) => [code, (await getTranslator(code))(SECTION_KEY[kind])] as const)));
});

/**
 * Đường dẫn theo locale của một đối tượng catalog từ slug của các bản dịch; bản ở locale đã tắt bị bỏ.
 *
 * @param kind - Loại trang.
 * @param slugs - Slug theo locale (bản dịch đã xuất bản).
 * @returns {@link LocalizedPaths} cho hreflang/sitemap.
 */
export async function localizedPaths(kind: CatalogKind, slugs: { locale: string; slug: string }[]): Promise<LocalizedPaths> {
  const sections = await sectionsOf(kind);
  const paths: LocalizedPaths = {};
  for (const { locale, slug } of slugs) {
    if (sections[locale]) paths[locale] = `/${encodeURIComponent(sections[locale])}/${encodeURIComponent(slug)}`;
  }
  return paths;
}

/**
 * Đường dẫn theo locale của mọi đối tượng công khai cùng loại (sản phẩm published, danh mục/bộ sưu tập chưa xoá).
 *
 * @param kind - Loại trang.
 * @returns Map id → {@link LocalizedPaths}; BFF lỗi thì rỗng.
 */
export const catalogPaths = cache(async (kind: CatalogKind): Promise<Map<string, LocalizedPaths>> => {
  const slugs = (await publicSlugs(kind)) ?? [];
  const byId = new Map<string, typeof slugs>();
  for (const slug of slugs) byId.set(slug.id, [...(byId.get(slug.id) ?? []), slug]);
  const pages = new Map<string, LocalizedPaths>();
  for (const [id, items] of byId) {
    const paths = await localizedPaths(kind, items);
    if (Object.keys(paths).length > 0) pages.set(id, paths);
  }
  return pages;
});
