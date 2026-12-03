import {
  Alert,
  Box,
  BrandScene,
  Button,
  EmptyState,
  ProductMedia,
} from "@minibox/ui";
import type { Metadata } from "next";
import Link from "next/link";
import type { ReactNode } from "react";
import { StoreShell } from "@/components/layout/store-shell";
import { currentStorefront, type Storefront } from "@/lib/bff";
import { getTranslator, locales as enabledLocales } from "@/lib/i18n";
import { localePath, pageMetadata, sectionPath, siteUrl } from "@/lib/seo";

/**
 * Đường dẫn trang chủ theo mọi locale đang bật (chuỗi giao diện luôn có, thiếu key rơi về fallback).
 *
 * @returns `{ <locale>: "/" }` cho {@link pageMetadata} và sitemap.
 */
export const homePaths = async (): Promise<Record<string, string>> =>
  Object.fromEntries((await enabledLocales()).map((l) => [l.code, "/"]));

/**
 * Metadata SEO của trang chủ theo locale.
 *
 * @param locale - Locale đã xác thực của trang.
 * @returns hreflang + x-default, canonical tự trỏ, og:locale.
 */
export const homeMetadata = async (locale: string): Promise<Metadata> =>
  pageMetadata({ site: siteUrl(), locale, paths: await homePaths() });

/** Lưới hộp: 2 cột mobile, 3 tablet, 4 laptop, 6 desktop lớn. */
const grid =
  "grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4 lg:grid-cols-4 2xl:grid-cols-6";

/** Một hộp danh mục/bộ sưu tập dẫn tới trang của nó: khối isometric + tên + mô tả ngắn. */
const TaxonBox = ({
  href,
  name,
  description,
  note,
}: {
  href: string;
  name: string;
  description?: string | null;
  note?: string;
}) => (
  <Box asChild interactive className="flex h-full flex-col gap-3">
    <Link href={href}>
      <ProductMedia alt="" className="-mx-1 -mt-1" />
      <div className="flex flex-col gap-1">
        <h3 className="font-display text-base font-semibold text-balance">
          {name}
        </h3>
        {description && (
          <p className="line-clamp-2 text-sm text-muted">{description}</p>
        )}
        {note && <p className="font-mono text-xs text-muted">{note}</p>}
      </div>
    </Link>
  </Box>
);

/** Một khối nội dung của trang chủ có tiêu đề h2, câu dẫn và neo cho điều hướng. */
const Section = ({
  id,
  title,
  lead,
  children,
}: {
  id: string;
  title: string;
  lead: string;
  children: ReactNode;
}) => (
  <section
    id={id}
    aria-labelledby={`${id}-title`}
    className="mx-auto flex max-w-page scroll-mt-20 flex-col gap-5 px-4 py-10 sm:px-6 lg:px-8"
  >
    <div className="flex flex-col gap-1">
      <h2
        id={`${id}-title`}
        className="font-display text-xl font-semibold sm:text-2xl"
      >
        {title}
      </h2>
      <p className="max-w-prose text-muted">{lead}</p>
    </div>
    {children}
  </section>
);

/**
 * Trang chủ shop theo locale trong khung cửa hàng: phần mở đầu trên cảnh rừng với ảnh hộp dự phòng (cảnh 3D thật ở M6), rồi các
 * hộp danh mục và bộ sưu tập công khai từ catalog; trống thì hiện trạng thái trống, catalog lỗi thì báo lỗi kèm tải lại.
 *
 * @param props - `locale` của trang (`vi` ở `/`, locale khác ở `/<locale>`).
 * @returns Trang chủ.
 */
export const Home = async ({ locale }: { locale: string }) => {
  const [t, storefront] = await Promise.all([
    getTranslator(locale),
    currentStorefront(locale),
  ]);
  const home = localePath(locale, "/");
  const body = (data: Storefront | null): ReactNode => {
    if (!data)
      return (
        <div className="mx-auto max-w-page px-4 py-10 sm:px-6 lg:px-8">
          <Alert
            tone="warning"
            title={t("home.error.title")}
            action={
              <Button asChild variant="secondary">
                <a href={home}>{t("home.error.retry")}</a>
              </Button>
            }
          >
            {t("home.error.description")}
          </Alert>
        </div>
      );
    if (data.categories.length === 0 && data.collections.length === 0)
      return (
        <div className="mx-auto max-w-page px-4 py-10 sm:px-6 lg:px-8">
          <EmptyState
            title={t("home.empty.title")}
            description={t("home.empty.description")}
            action={
              <Button asChild variant="secondary">
                <Link href={localePath(locale, "/register")}>
                  {t("home.empty.action")}
                </Link>
              </Button>
            }
          />
        </div>
      );
    return (
      <>
        {data.categories.length > 0 && (
          <Section
            id="danh-muc"
            title={t("home.categories.title")}
            lead={t("home.categories.lead")}
          >
            <ul className={grid}>
              {data.categories.map((category) => (
                <li key={category.id}>
                  <TaxonBox
                    href={sectionPath(locale, t("route.category"), category.slug)}
                    name={category.name}
                    description={category.description}
                    note={
                      category.children.length > 0
                        ? t("home.categories.children", {
                            count: category.children.length,
                          })
                        : undefined
                    }
                  />
                </li>
              ))}
            </ul>
          </Section>
        )}
        {data.collections.length > 0 && (
          <Section
            id="bo-suu-tap"
            title={t("home.collections.title")}
            lead={t("home.collections.lead")}
          >
            <ul className={grid}>
              {data.collections.map((collection) => (
                <li key={collection.id}>
                  <TaxonBox
                    href={sectionPath(locale, t("route.collection"), collection.slug)}
                    name={collection.name}
                    description={collection.description}
                  />
                </li>
              ))}
            </ul>
          </Section>
        )}
      </>
    );
  };
  // Gọi thẳng (không <StoreShell>) để test render được server component async lồng nhau.
  return StoreShell({
    locale,
    current: "home",
    children: (
      <>
        <BrandScene />
        <div className="mx-auto grid max-w-page items-center gap-8 px-4 pt-10 pb-6 sm:grid-cols-[1fr_minmax(0,18rem)] sm:px-6 lg:grid-cols-[1fr_minmax(0,24rem)] lg:px-8 lg:pt-16">
          <div className="flex animate-rise flex-col items-start gap-4">
            <h1 className="font-display text-3xl font-semibold text-balance sm:text-4xl 2xl:text-5xl">
              {t("home.title")}
            </h1>
            <p className="max-w-prose text-lg text-muted">
              {t("home.tagline")}
            </p>
            {storefront && storefront.categories.length > 0 && (
              <Button asChild>
                <Link href={`${home}#danh-muc`}>{t("home.cta")}</Link>
              </Button>
            )}
          </div>
          <ProductMedia
            alt={t("home.hero.image")}
            aspect="square"
            className="mx-auto w-full max-w-72 sm:max-w-none"
          />
        </div>
        {body(storefront)}
      </>
    ),
  });
};
