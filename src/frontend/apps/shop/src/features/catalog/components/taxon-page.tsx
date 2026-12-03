import { Alert, Button } from "@minibox/ui";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound, permanentRedirect } from "next/navigation";
import { cache } from "react";
import { StoreBreadcrumb } from "@/components/layout/store-breadcrumb";
import { StoreShell } from "@/components/layout/store-shell";
import { currentStorefront, searchProducts, slugRedirect } from "@/lib/bff";
import { getTranslator } from "@/lib/i18n";
import { breadcrumbJsonLd, jsonLd, localePath, pageMetadata, sectionPath, siteUrl } from "@/lib/seo";
import { STORE_TEXT, type StoreTextKey } from "@/lib/store-copy";
import { findTaxon, type TaxonKind, type TaxonScope } from "../services/taxon";
import { catalogPaths } from "../services/seo";
import { ProductBrowser } from "./product-browser";

/** Đường dẫn của một trang danh mục/bộ sưu tập: locale, tiền tố mục theo locale (`route.*`) và slug. */
export type TaxonRoute = { locale: string; section: string; slug: string };

/**
 * Xác định trang theo URL: tiền tố mục (`route.category`/`route.collection` của locale) cho biết loại, slug hiện hành trong cây
 * cửa hàng cho biết taxon. Slug cũ → chuyển hướng vĩnh viễn (308) tới slug hiện hành; tiền tố lạ hoặc slug không có → 404.
 * Cùng một lần gọi cho metadata và trang (React `cache`).
 *
 * @param route - {@link TaxonRoute}.
 * @returns Loại, taxon, danh mục cha và dữ liệu cửa hàng; `storefront` null khi BFF lỗi (trang hiện trạng thái lỗi).
 */
const resolve = cache(async (locale: string, section: string, slug: string) => {
  const [t, storefront] = await Promise.all([getTranslator(locale), currentStorefront(locale)]);
  const kinds: Record<string, TaxonKind> = { [t("route.category")]: "category", [t("route.collection")]: "collection" };
  const kind = kinds[section];
  if (!kind) notFound();
  if (!storefront) return { t, kind, storefront, found: null };
  const found = findTaxon(storefront, kind, slug);
  if (!found) {
    const current = await slugRedirect(kind, slug, locale);
    if (current) permanentRedirect(sectionPath(locale, section, current));
    notFound();
  }
  return { t, kind, storefront, found };
});

/**
 * Metadata của trang danh mục/bộ sưu tập: tiêu đề và mô tả theo bản dịch, canonical tự trỏ, hreflang tới mọi bản dịch đã xuất
 * bản; trang đang hiện bản dịch fallback thì `noindex`.
 *
 * @param route - {@link TaxonRoute}.
 * @returns Metadata.
 */
export const taxonMetadata = async ({ locale, section, slug }: TaxonRoute): Promise<Metadata> => {
  const { kind, found } = await resolve(locale, section, slug);
  if (!found) return {};
  return {
    title: found.taxon.name,
    description: found.taxon.description ?? undefined,
    ...pageMetadata({ site: siteUrl(), locale, ...(await taxonPaths(locale, section, slug, kind, found.taxon)) }),
  };
};

/**
 * Đường dẫn theo locale của taxon cho hreflang: các bản đã xuất bản (từ danh sách slug công khai), luôn gồm bản đang hiện nếu nó
 * là bản dịch của locale này; `path` là đường dẫn của trang hiện tại.
 */
const taxonPaths = async (locale: string, section: string, slug: string, kind: TaxonKind, taxon: { id: string; locale: string }) => {
  const path = `/${encodeURIComponent(section)}/${encodeURIComponent(slug)}`;
  const published = (await catalogPaths(kind)).get(taxon.id) ?? {};
  const paths = taxon.locale === locale ? { ...published, [locale]: path } : Object.fromEntries(Object.entries(published).filter(([code]) => code !== locale));
  return { paths, path };
};

/** Key chuỗi client của {@link ProductBrowser}. */
const BROWSER_KEYS = Object.keys(STORE_TEXT).filter((key) => key.startsWith("catalog.")) as StoreTextKey[];

/**
 * Trang danh mục (gồm sản phẩm của danh mục con, có lối vào danh mục con) hoặc bộ sưu tập (lọc thêm theo danh mục) trong khung
 * cửa hàng: đường dẫn, tiêu đề, mô tả, rồi {@link ProductBrowser}. Dựng tĩnh theo yêu cầu đầu tiên và làm mới sau 60 giây (ISR).
 *
 * @param route - {@link TaxonRoute}.
 * @returns Trang danh sách.
 * @remarks ponytail: chưa làm mới ngay khi xuất bản (chờ tối đa 60 giây); thêm revalidatePath khi catalog phát sự kiện tới shop.
 */
export const TaxonPage = async ({ locale, section, slug }: TaxonRoute) => {
  const { t, kind, storefront, found } = await resolve(locale, section, slug);
  const current = kind === "category" ? "categories" : "collections";
  const home = localePath(locale, "/");
  if (!storefront || !found)
    return StoreShell({
      locale,
      current,
      children: (
        <div className="mx-auto max-w-page px-4 py-10 sm:px-6 lg:px-8">
          <Alert
            tone="warning"
            title={t("home.error.title")}
            action={
              <Button asChild variant="secondary">
                <a href={sectionPath(locale, section, slug)}>{t("home.error.retry")}</a>
              </Button>
            }
          >
            {t("home.error.description")}
          </Alert>
        </div>
      ),
    });
  const { taxon, trail } = found;
  const scope: TaxonScope = kind === "category" ? { categoryId: taxon.id } : { taxonId: taxon.id };
  const initial = await searchProducts({ ...(locale === "vi" ? {} : { locale }), ...scope });
  const categories: { id: string; name: string }[] = [];
  const flatten = (nodes: typeof storefront.categories) =>
    nodes.forEach((node) => {
      categories.push({ id: node.id, name: node.name });
      flatten(node.children);
    });
  if (kind === "collection") flatten(storefront.categories);
  const children = taxon.children ?? [];
  const breadcrumb = [
    { label: t("shell.nav.home"), href: home },
    ...(kind === "collection" ? [{ label: t("shell.nav.collections"), href: `${home}#bo-suu-tap` }] : []),
    ...trail.map((parent) => ({ label: parent.name, href: sectionPath(locale, section, parent.slug) })),
    { label: taxon.name },
  ];
  // Gọi thẳng (không <StoreShell>) để test render được server component async lồng nhau.
  return StoreShell({
    locale,
    current,
    children: (
      <div className="mx-auto flex max-w-page flex-col gap-6 px-4 py-6 sm:px-6 lg:px-8 lg:py-10">
        <StoreBreadcrumb items={breadcrumb} />
        <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLd(breadcrumbJsonLd(siteUrl(), breadcrumb, siteUrl() + sectionPath(locale, section, slug))) }} />
        <header className="flex flex-col gap-2">
          <h1 className="font-display text-2xl font-semibold text-balance sm:text-3xl">{taxon.name}</h1>
          {taxon.description && <p className="max-w-prose text-muted">{taxon.description}</p>}
        </header>
        {children.length > 0 && (
          <nav aria-label={t("catalog.subcategories")}>
            <ul className="flex flex-wrap gap-2">
              {children.map((child) => (
                <li key={child.id}>
                  <Button asChild variant="secondary">
                    <Link href={sectionPath(locale, section, child.slug)}>{child.name}</Link>
                  </Button>
                </li>
              ))}
            </ul>
          </nav>
        )}
        <ProductBrowser
          locale={locale}
          scope={scope}
          initial={initial}
          categories={categories}
          productSection={t("route.product")}
          text={Object.fromEntries(BROWSER_KEYS.map((key) => [key, t(key)]))}
        />
      </div>
    ),
  });
};
