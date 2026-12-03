import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { isProductSection, ProductPage, productMetadata } from "@/features/catalog/components/product-page";
import { TaxonPage, taxonMetadata } from "@/features/catalog/components/taxon-page";
import { locales } from "@/lib/i18n";

/** ISR: dựng khi có yêu cầu đầu tiên, làm mới sau 60 giây (spec §6.2). */
export const revalidate = 60;

/**
 * Không dựng sẵn lúc build (build không gọi được BFF); mảng rỗng vẫn bật ISR cho mọi slug theo yêu cầu.
 *
 * @returns Danh sách rỗng.
 */
export const generateStaticParams = async (): Promise<{ locale: string; section: string }[]> => [];

// Next không cho hai tên segment động cùng cấp, nên đường dẫn hai đoạn `/<tiền tố mục>/<slug>` của bản tiếng Việt nằm dưới
// `[locale]`: `params.locale` là tiền tố mục, `params.section` là slug. Root layout `[locale]` đặt `lang="vi"` vì tiền tố không phải
// locale đang bật.
type Props = { params: Promise<{ locale: string; section: string }> };

/** Đường dẫn trang tiếng Việt; đoạn đầu là locale đang bật (vd. `/en/abc`) thì 404 (locale khác không có trang hai đoạn). */
const route = async ({ params }: Props) => {
  const { locale: section, section: slug } = await params;
  if ((await locales()).some((locale) => locale.code === section)) notFound();
  return { locale: "vi", section, slug };
};

/**
 * Metadata trang danh mục/bộ sưu tập/sản phẩm tiếng Việt.
 *
 * @param props - `params.locale` là tiền tố mục (`danh-muc`, `bo-suu-tap`, `san-pham`), `params.section` là slug.
 * @returns Metadata.
 */
export const generateMetadata = async (props: Props): Promise<Metadata> => {
  const target = await route(props);
  return (await isProductSection(target.locale, target.section)) ? productMetadata(target) : taxonMetadata(target);
};

/**
 * Trang danh mục/bộ sưu tập/sản phẩm tiếng Việt ở `/<tiền tố mục>/<slug>` (tiền tố `route.product` là trang sản phẩm).
 *
 * @param props - `params.locale` là tiền tố mục, `params.section` là slug.
 * @returns Trang danh sách hoặc trang sản phẩm.
 */
const Page = async (props: Props) => {
  const target = await route(props);
  return (await isProductSection(target.locale, target.section)) ? <ProductPage {...target} /> : <TaxonPage {...target} />;
};

export default Page;
