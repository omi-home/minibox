import type { MetadataRoute } from "next";
import { homePaths } from "@/features/catalog/components/home";
import { catalogPaths } from "@/features/catalog/services/seo";
import { siteUrl, sitemapEntries } from "@/lib/seo";

/** Sinh mỗi request: danh sách locale và slug lấy từ localization/catalog lúc chạy. */
export const dynamic = "force-dynamic";

/**
 * Sitemap của shop: trang chủ, danh mục, bộ sưu tập và sản phẩm published, mỗi bản dịch đã xuất bản theo locale kèm alternate
 * (`xhtml:link`).
 *
 * @returns Mục sitemap; bài viết thêm ở M6.
 */
const sitemap = async (): Promise<MetadataRoute.Sitemap> => {
  const [home, categories, collections, products] = await Promise.all([
    homePaths(),
    catalogPaths("category"),
    catalogPaths("collection"),
    catalogPaths("product"),
  ]);
  return sitemapEntries(siteUrl(), [home, ...categories.values(), ...collections.values(), ...products.values()]);
};

export default sitemap;
