import { type BffShopClient, type BffShopComponents, createBffShopClient } from "@minibox/api-clients";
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
 * Locale, các locale đang bật, chuỗi namespace `shop` và provider đăng nhập của trang (một lần gọi BFF mỗi locale mỗi lần render).
 *
 * @param urlLocale - Tiền tố `/<locale>/` của đường dẫn; bỏ trống là trang `vi` ở gốc.
 * @returns Dữ liệu giao diện; BFF lỗi thì {@link FALLBACK_UI}.
 */
export const currentUi = cache(
  async (urlLocale?: string): Promise<Ui> =>
    (await (await bff()).GET("/api/ui", { params: { query: urlLocale ? { locale: urlLocale } : {} } }).catch(() => undefined))?.data ?? FALLBACK_UI,
);

/** Danh mục và bộ sưu tập công khai theo locale (`GET /api/storefront`). */
export type Storefront = BffShopComponents["schemas"]["Storefront"];

/**
 * Danh mục và bộ sưu tập công khai của trang (một lần gọi BFF mỗi locale mỗi lần render; khung và trang chủ dùng chung).
 *
 * @param locale - Locale của trang (`vi` ở gốc).
 * @returns Dữ liệu cửa hàng; BFF/catalog lỗi thì `null` để trang hiện trạng thái lỗi.
 */
export const currentStorefront = cache(
  async (locale: string): Promise<Storefront | null> =>
    (await (await bff()).GET("/api/storefront", { params: { query: locale === "vi" ? {} : { locale } } }).catch(() => undefined))?.data ?? null,
);
