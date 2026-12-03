import type { Metadata } from "next";
import { TaxonPage, taxonMetadata } from "@/features/catalog/components/taxon-page";

/** ISR: dựng khi có yêu cầu đầu tiên, làm mới sau 60 giây (spec §6.2). */
export const revalidate = 60;

/**
 * Không dựng sẵn lúc build (build không gọi được BFF); mảng rỗng vẫn bật ISR cho mọi slug theo yêu cầu.
 *
 * @returns Danh sách rỗng.
 */
export const generateStaticParams = async (): Promise<{ section: string; slug: string }[]> => [];

type Props = { params: Promise<{ section: string; slug: string }> };

/**
 * Metadata trang danh mục/bộ sưu tập tiếng Việt.
 *
 * @param props - `params.section` là tiền tố mục (`danh-muc`, `bo-suu-tap`), `params.slug` là slug.
 * @returns Metadata.
 */
export const generateMetadata = async ({ params }: Props): Promise<Metadata> => taxonMetadata({ locale: "vi", ...(await params) });

/**
 * Trang danh mục/bộ sưu tập tiếng Việt ở `/<tiền tố mục>/<slug>`.
 *
 * @param props - `params.section` và `params.slug`.
 * @returns Trang danh sách.
 */
const Page = async ({ params }: Props) => <TaxonPage locale="vi" {...await params} />;

export default Page;
