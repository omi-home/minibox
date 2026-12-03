import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { isProductSection, ProductPage, productMetadata } from "@/features/catalog/components/product-page";
import { TaxonPage, taxonMetadata } from "@/features/catalog/components/taxon-page";
import { pageLocale } from "@/lib/i18n";

/** ISR như bản tiếng Việt (xem `app/[locale]/[section]/page.tsx`). */
export const revalidate = 60;

/**
 * Không dựng sẵn lúc build; mảng rỗng vẫn bật ISR theo yêu cầu.
 *
 * @returns Danh sách rỗng.
 */
export const generateStaticParams = async (): Promise<{ locale: string; section: string; slug: string }[]> => [];

type Props = { params: Promise<{ locale: string; section: string; slug: string }> };

/** Đường dẫn đã xác thực locale: locale chưa bật hoặc `vi` (đã ở gốc) thì 404. */
const route = async ({ params }: Props) => {
  const { locale: prefix, section, slug } = await params;
  const locale = await pageLocale(prefix);
  if (locale === "vi" || locale !== prefix) notFound();
  return { locale, section, slug };
};

/**
 * Metadata trang danh mục/bộ sưu tập/sản phẩm theo locale.
 *
 * @param props - `params` gồm locale, tiền tố mục theo locale và slug.
 * @returns Metadata.
 */
export const generateMetadata = async (props: Props): Promise<Metadata> => {
  const target = await route(props);
  return (await isProductSection(target.locale, target.section)) ? productMetadata(target) : taxonMetadata(target);
};

/**
 * Trang danh mục/bộ sưu tập/sản phẩm của locale khác `vi` ở `/<locale>/<tiền tố mục>/<slug>`.
 *
 * @param props - `params` gồm locale, tiền tố mục và slug.
 * @returns Trang danh sách hoặc trang sản phẩm.
 */
const LocaleTaxonPage = async (props: Props) => {
  const target = await route(props);
  return (await isProductSection(target.locale, target.section)) ? <ProductPage {...target} /> : <TaxonPage {...target} />;
};

export default LocaleTaxonPage;
