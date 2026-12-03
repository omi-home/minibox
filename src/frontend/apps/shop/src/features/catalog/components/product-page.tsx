import { Alert, Button } from "@minibox/ui";
import type { Metadata } from "next";
import { notFound, permanentRedirect } from "next/navigation";
import { cache } from "react";
import { StoreBreadcrumb } from "@/components/layout/store-breadcrumb";
import { StoreShell } from "@/components/layout/store-shell";
import { currentStorefront, type ProductPage as ProductPageData, productPage, slugRedirect } from "@/lib/bff";
import { getTranslator } from "@/lib/i18n";
import { breadcrumbJsonLd, jsonLd, localePath, pageMetadata, sectionPath, siteUrl } from "@/lib/seo";
import { STORE_TEXT, type StoreTextKey } from "@/lib/store-copy";
import { categoryTrail, imagesOf, isPurchasable, pickRendition } from "../services/product";
import { localizedPaths } from "../services/seo";
import type { TaxonRoute } from "./taxon-page";
import { ProductView } from "./product-view";

/**
 * Đường dẫn có phải trang sản phẩm không: tiền tố mục bằng chuỗi `route.product` của locale (vd. `san-pham`, `products`).
 *
 * @param locale - Locale của trang.
 * @param section - Tiền tố mục trên URL.
 * @returns `true` nếu là trang sản phẩm.
 */
export const isProductSection = async (locale: string, section: string) => (await getTranslator(locale))("route.product") === section;

/**
 * Xác định sản phẩm theo URL: slug cũ hoặc slug khác slug hiện hành của bản đang hiện → chuyển hướng vĩnh viễn (308); không có → 404.
 * Cùng một lần gọi cho metadata và trang (React `cache`).
 *
 * @returns Translator, trang sản phẩm (`null` khi BFF lỗi: trang hiện trạng thái lỗi).
 */
const resolve = cache(async (locale: string, section: string, slug: string) => {
  const [t, page] = await Promise.all([getTranslator(locale), productPage(slug, locale)]);
  if (page === "missing") {
    const current = await slugRedirect("product", slug, locale);
    if (current) permanentRedirect(sectionPath(locale, section, current));
    notFound();
  }
  if (page && page.slug !== slug) permanentRedirect(sectionPath(locale, section, page.slug));
  return { t, page };
});

/**
 * Metadata trang sản phẩm: tiêu đề theo tên, canonical tự trỏ, hreflang tới mọi bản dịch (`alternates`); đang hiện bản dịch
 * fallback thì `noindex` và không tự nhận là bản của locale này.
 *
 * @param route - {@link TaxonRoute} với `section` là tiền tố trang sản phẩm.
 * @returns Metadata.
 */
export const productMetadata = async ({ locale, section, slug }: TaxonRoute): Promise<Metadata> => {
  const { page } = await resolve(locale, section, slug);
  if (!page) return {};
  const path = `/${encodeURIComponent(section)}/${encodeURIComponent(slug)}`;
  return {
    title: page.name,
    description: page.description?.slice(0, 160) ?? undefined,
    ...pageMetadata({ site: siteUrl(), locale, paths: await productPaths(locale, path, page), path }),
  };
};

/** Đường dẫn theo locale cho hreflang: mọi bản dịch; trang fallback không có bản của locale đang xem (`path` là trang hiện tại). */
const productPaths = async (locale: string, path: string, page: ProductPageData) => {
  const paths = await localizedPaths("product", page.alternates);
  if (page.locale === locale) paths[locale] = path;
  else delete paths[locale];
  return paths;
};

/**
 * JSON-LD `Product` theo locale: tên, mô tả, ảnh, SKU, khoảng giá VND (`AggregateOffer`) của biến thể mua được (còn hàng); không
 * biến thể nào mua được thì khoảng giá của biến thể có giá, hết hàng.
 */
const productJsonLd = (site: string, url: string, page: ProductPageData) => {
  const purchasable = page.variants.filter(isPurchasable);
  const inStock = purchasable.length > 0;
  const prices = (inStock ? purchasable : page.variants).flatMap((variant) => (variant.price === null ? [] : [variant.price]));
  const image = imagesOf(page, undefined).flatMap((item) => {
    const path = pickRendition(item.renditions, 960)?.path;
    return path ? [path.startsWith("/") ? site + path : path] : [];
  });
  return {
    "@context": "https://schema.org",
    "@type": "Product",
    name: page.name,
    ...(page.description ? { description: page.description } : {}),
    ...(image.length > 0 ? { image } : {}),
    ...(page.variants[0] ? { sku: page.variants[0].sku } : {}),
    url,
    ...(prices.length > 0
      ? {
          offers: {
            "@type": "AggregateOffer",
            priceCurrency: "VND",
            lowPrice: Math.min(...prices),
            highPrice: Math.max(...prices),
            offerCount: prices.length,
            availability: inStock ? "https://schema.org/InStock" : "https://schema.org/OutOfStock",
          },
        }
      : {}),
  };
};

/** Key chuỗi client của {@link ProductView}. */
const VIEW_KEYS = Object.keys(STORE_TEXT).filter((key) => key.startsWith("product.") || key.startsWith("catalog.price.")) as StoreTextKey[];

/**
 * Trang sản phẩm trong khung cửa hàng: đường dẫn (trang chủ → danh mục cha → danh mục → sản phẩm) rồi {@link ProductView}. Dựng
 * tĩnh theo yêu cầu đầu tiên và làm mới sau 60 giây (ISR); lựa chọn biến thể và tiền tệ xử lý ở trình duyệt.
 *
 * @param route - {@link TaxonRoute} với `section` là tiền tố trang sản phẩm.
 * @returns Trang sản phẩm.
 */
export const ProductPage = async ({ locale, section, slug }: TaxonRoute) => {
  const [{ t, page }, storefront] = await Promise.all([resolve(locale, section, slug), currentStorefront(locale)]);
  const home = localePath(locale, "/");
  if (!page)
    return StoreShell({
      locale,
      current: "categories",
      children: (
        <div className="mx-auto max-w-page px-4 py-10 sm:px-6 lg:px-8">
          <Alert
            tone="warning"
            title={t("product.error.title")}
            action={
              <Button asChild variant="secondary">
                <a href={sectionPath(locale, section, slug)}>{t("product.error.retry")}</a>
              </Button>
            }
          >
            {t("product.error.description")}
          </Alert>
        </div>
      ),
    });
  const categorySection = t("route.category");
  const breadcrumb = [
    { label: t("shell.nav.home"), href: home },
    ...categoryTrail(storefront?.categories ?? [], page.categoryId).map((category) => ({ label: category.name, href: sectionPath(locale, categorySection, category.slug) })),
    { label: page.name },
  ];
  const site = siteUrl();
  const url = site + sectionPath(locale, section, slug);
  // Gọi thẳng (không <StoreShell>) để test render được server component async lồng nhau.
  return StoreShell({
    locale,
    current: "categories",
    children: (
      <div className="mx-auto flex max-w-page flex-col gap-6 px-4 py-6 sm:px-6 lg:px-8 lg:py-10">
        <StoreBreadcrumb items={breadcrumb} />
        <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLd(productJsonLd(site, url, page)) }} />
        <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLd(breadcrumbJsonLd(site, breadcrumb, url)) }} />
        <ProductView locale={locale} page={page} text={Object.fromEntries(VIEW_KEYS.map((key) => [key, t(key)]))} />
      </div>
    ),
  });
};
