import { type BffShopClient, type BffShopComponents, type BffShopPaths, createBffShopClient } from "@minibox/api-clients";
import { headers } from "next/headers";
import { cache } from "react";

/** Trạng thái phiên do bff-shop trả (`GET /api/session`); token không bao giờ tới Next. */
export type Session = BffShopComponents["schemas"]["Session"];

/** Dữ liệu giao diện theo locale của trang (`GET /api/ui`). */
export type Ui = BffShopComponents["schemas"]["Ui"];

/** Provider đăng nhập xã hội. */
export type SocialProvider = BffShopComponents["schemas"]["SocialProvider"];

/** Header của request trình duyệt chuyển tiếp sang BFF: phiên, ngôn ngữ, origin. */
const FORWARDED_HEADERS = ["cookie", "accept-language", "origin"];

/**
 * URL nội bộ của bff-shop.
 *
 * @returns `BFF_SHOP_URL`.
 * @throws Error khi thiếu `BFF_SHOP_URL`.
 */
export function bffUrl(): string {
  const url = process.env.BFF_SHOP_URL;
  if (!url) throw new Error("Thiếu BFF_SHOP_URL");
  return url;
}

/**
 * Client bff-shop cho Server Component: gọi qua mạng nội bộ, chuyển tiếp cookie phiên, `Accept-Language` và `Origin` của
 * request hiện tại; không cache (dữ liệu theo khách).
 *
 * @returns Client có kiểu sinh từ `contracts/openapi/bff-shop.yaml`.
 */
export async function bff(): Promise<BffShopClient> {
  const incoming = await headers();
  const forwarded = Object.fromEntries(FORWARDED_HEADERS.flatMap((name) => (incoming.get(name) ? [[name, incoming.get(name)!]] : [])));
  return createBffShopClient(bffUrl(), { headers: forwarded, fetch: (request) => fetch(request, { cache: "no-store" }) });
}

/**
 * Số giây dữ liệu công khai của bff-shop (chuỗi giao diện, danh mục, sản phẩm) được giữ trong cache trang ISR: 60, hoặc
 * `SHOP_REVALIDATE_SECONDS` (e2e đặt 1 để thấy sớm locale/chuỗi vừa xuất bản qua admin).
 */
export const PUBLIC_REVALIDATE_SECONDS = Number(process.env.SHOP_REVALIDATE_SECONDS) || 60;

/**
 * Client bff-shop cho dữ liệu công khai (giống nhau với mọi khách): không chuyển tiếp cookie/header của request nên trang dùng nó
 * dựng tĩnh được (ISR); kết quả fetch giữ {@link PUBLIC_REVALIDATE_SECONDS} giây.
 *
 * @returns Client có kiểu sinh từ `contracts/openapi/bff-shop.yaml`.
 */
export function publicBff(): BffShopClient {
  return createBffShopClient(bffUrl(), { fetch: (request) => fetch(request, { next: { revalidate: PUBLIC_REVALIDATE_SECONDS } }) });
}

/** Phiên khi BFF lỗi: coi như khách chưa đăng nhập. */
const ANONYMOUS: Session = { status: "anonymous", linkProvider: null };

/**
 * Phiên của request (một lần gọi BFF mỗi lần render).
 *
 * @returns Trạng thái phiên; BFF lỗi thì {@link ANONYMOUS}.
 */
export const currentSession = cache(async (): Promise<Session> => (await (await bff()).GET("/api/session").catch(() => undefined))?.data ?? ANONYMOUS);

/** Giao diện khi BFF lỗi: chỉ tiếng Việt, chuỗi mặc định trong code. */
const FALLBACK_UI: Ui = { locale: "vi", locales: [{ code: "vi", name: "Tiếng Việt" }], messages: {}, socialProviders: [] };

/**
 * Locale, các locale đang bật, chuỗi namespace `shop` và provider đăng nhập của trang (một lần gọi BFF mỗi locale mỗi lần render;
 * dữ liệu công khai, xem {@link publicBff}).
 *
 * @param urlLocale - Tiền tố `/<locale>/` của đường dẫn; bỏ trống là trang `vi` ở gốc.
 * @returns Dữ liệu giao diện; BFF lỗi thì {@link FALLBACK_UI}.
 */
export const currentUi = cache(
  async (urlLocale?: string): Promise<Ui> =>
    (await publicBff().GET("/api/ui", { params: { query: urlLocale ? { locale: urlLocale } : {} } }).catch(() => undefined))?.data ?? FALLBACK_UI,
);

/** Danh mục và bộ sưu tập công khai theo locale (`GET /api/storefront`). */
export type Storefront = BffShopComponents["schemas"]["Storefront"];

/**
 * Danh mục và bộ sưu tập công khai của trang (một lần gọi BFF mỗi locale mỗi lần render; khung, trang chủ và trang danh mục dùng
 * chung; dữ liệu công khai, xem {@link publicBff}).
 *
 * @param locale - Locale của trang (`vi` ở gốc).
 * @returns Dữ liệu cửa hàng; BFF/catalog lỗi thì `null` để trang hiện trạng thái lỗi.
 */
export const currentStorefront = cache(
  async (locale: string): Promise<Storefront | null> =>
    (await publicBff().GET("/api/storefront", { params: { query: locale === "vi" ? {} : { locale } } }).catch(() => undefined))?.data ?? null,
);

/** Kết quả tìm của trang danh sách: sản phẩm (gom theo sản phẩm) và facet (`GET /api/search`). */
export type SearchResults = BffShopComponents["schemas"]["SearchResults"];

/** Tham số tìm của bff-shop `GET /api/search` (locale theo tiền tố URL, bỏ trống là `vi`). */
export type SearchQuery = NonNullable<BffShopPaths["/api/search"]["get"]["parameters"]["query"]>;

/**
 * Sản phẩm của trang danh mục/bộ sưu tập lúc dựng trang (dữ liệu công khai, xem {@link publicBff}).
 *
 * @param query - Bộ lọc gửi bff-shop, có `categoryId` hoặc `taxonId`.
 * @returns Kết quả; BFF/catalog lỗi thì `null` để trang hiện trạng thái lỗi.
 */
export async function searchProducts(query: SearchQuery): Promise<SearchResults | null> {
  return (await publicBff().GET("/api/search", { params: { query } }).catch(() => undefined))?.data ?? null;
}

/**
 * Slug hiện hành của đối tượng công khai từng dùng slug cũ, để trang chuyển hướng vĩnh viễn.
 *
 * @param kind - Loại đối tượng.
 * @param slug - Slug trên URL.
 * @param locale - Locale của trang.
 * @returns Slug hiện hành; không có (hoặc BFF lỗi) thì `null`.
 */
export async function slugRedirect(kind: "product" | "category" | "collection", slug: string, locale: string): Promise<string | null> {
  const response = await publicBff()
    .GET("/api/slug-redirects/{kind}/{slug}", { params: { path: { kind, slug }, query: locale === "vi" ? {} : { locale } } })
    .catch(() => undefined);
  return response?.data?.slug ?? null;
}

/** Slug hiện hành của một đối tượng công khai ở một locale có bản dịch (`GET /api/slugs/{kind}`). */
export type PublicSlug = BffShopComponents["schemas"]["PublicSlug"];

/**
 * Slug hiện hành ở mọi locale có bản dịch của mọi đối tượng công khai cùng loại, cho sitemap và hreflang (dữ liệu công khai, xem
 * {@link publicBff}). Cùng một lần gọi trong một lần render (React `cache`).
 *
 * @param kind - Loại đối tượng.
 * @returns Danh sách slug; BFF lỗi thì `null`.
 */
export const publicSlugs = cache(
  async (kind: "product" | "category" | "collection"): Promise<PublicSlug[] | null> =>
    (await publicBff().GET("/api/slugs/{kind}", { params: { path: { kind } } }).catch(() => undefined))?.data ?? null,
);

/** Trang sản phẩm của bff-shop `GET /api/products/{slug}`. */
export type ProductPage = BffShopComponents["schemas"]["ProductPage"];

/** Tiền tệ hiển thị kèm tỷ giá (`GET /api/currencies`). */
export type Currency = BffShopComponents["schemas"]["Currency"];

/**
 * Trang sản phẩm theo slug ở locale của trang (dữ liệu công khai, xem {@link publicBff}).
 *
 * @param slug - Slug trên URL.
 * @param locale - Locale của trang.
 * @returns Trang sản phẩm; `"missing"` khi không có sản phẩm published với slug đó; BFF lỗi thì `null`.
 */
export async function productPage(slug: string, locale: string): Promise<ProductPage | "missing" | null> {
  const result = await publicBff()
    .GET("/api/products/{slug}", { params: { path: { slug }, query: locale === "vi" ? {} : { locale } } })
    .catch(() => undefined);
  if (result?.response.status === 404) return "missing";
  return result?.data ?? null;
}
