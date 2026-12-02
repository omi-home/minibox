import createClient, { type Client, type ClientOptions } from "openapi-fetch";
import type { components as BffAdminComponents, paths as BffAdminPaths } from "./generated/bff-admin";
import type { components as BffShopComponents, paths as BffShopPaths } from "./generated/bff-shop";
import type { components as CatalogComponents, paths as CatalogPaths } from "./generated/catalog";
import type { components as ContentComponents, paths as ContentPaths } from "./generated/content";
import type { components as IdentityComponents, paths as IdentityPaths } from "./generated/identity";
import type { components as LocalizationComponents, paths as LocalizationPaths } from "./generated/localization";

export type { BffAdminComponents, BffAdminPaths, BffShopComponents, BffShopPaths, CatalogComponents, CatalogPaths, ContentComponents, ContentPaths, IdentityComponents, IdentityPaths, LocalizationComponents, LocalizationPaths };
export * from "./localization";

/** Client có kiểu của bff-admin (API theo màn hình của app admin), sinh từ `contracts/openapi/bff-admin.yaml`. */
export type BffAdminClient = Client<BffAdminPaths>;

/** Client có kiểu của bff-shop (API theo màn hình của app shop), sinh từ `contracts/openapi/bff-shop.yaml`. */
export type BffShopClient = Client<BffShopPaths>;

/** Client có kiểu của service catalog, sinh từ `contracts/openapi/catalog.yaml`. */
export type CatalogClient = Client<CatalogPaths>;

/** Client có kiểu của service content, sinh từ `contracts/openapi/content.yaml`. */
export type ContentClient = Client<ContentPaths>;

/** Client có kiểu của service localization, sinh từ `contracts/openapi/localization.yaml`. */
export type LocalizationClient = Client<LocalizationPaths>;

/** Client có kiểu của service identity, sinh từ `contracts/openapi/identity.yaml`. */
export type IdentityClient = Client<IdentityPaths>;

const SAFE = new Set(["GET", "HEAD", "OPTIONS"]);

/**
 * Tạo client openapi-fetch cho một service; request ghi tự kèm `Idempotency-Key` mới nếu chưa có (spec: mọi API ghi bắt buộc).
 *
 * @param baseUrl - Gốc URL của service, ví dụ `http://identity:8080`.
 * @param options - Tuỳ chọn openapi-fetch (headers chung như `authorization`, `fetch` thay thế…).
 * @returns Client có kiểu theo `Paths`.
 */
export function createApiClient<Paths extends object>(baseUrl: string, options: Omit<ClientOptions, "baseUrl"> = {}): Client<Paths> {
  const client = createClient<Paths>({ ...options, baseUrl });
  client.use({
    onRequest({ request }) {
      if (!SAFE.has(request.method) && !request.headers.has("idempotency-key")) request.headers.set("idempotency-key", crypto.randomUUID());
      return request;
    },
  });
  return client;
}

/**
 * Tạo client cho service identity.
 *
 * @param baseUrl - Gốc URL nội bộ của identity.
 * @param options - Tuỳ chọn openapi-fetch.
 * @returns Client identity có kiểu.
 */
export const createIdentityClient = (baseUrl: string, options?: Omit<ClientOptions, "baseUrl">): IdentityClient =>
  createApiClient<IdentityPaths>(baseUrl, options);

/**
 * Tạo client cho service localization.
 *
 * @param baseUrl - Gốc URL nội bộ của localization.
 * @param options - Tuỳ chọn openapi-fetch.
 * @returns Client localization có kiểu.
 */
export const createLocalizationClient = (baseUrl: string, options?: Omit<ClientOptions, "baseUrl">): LocalizationClient =>
  createApiClient<LocalizationPaths>(baseUrl, options);

/**
 * Tạo client cho service catalog.
 *
 * @param baseUrl - Gốc URL nội bộ của catalog.
 * @param options - Tuỳ chọn openapi-fetch.
 * @returns Client catalog có kiểu.
 */
export const createCatalogClient = (baseUrl: string, options?: Omit<ClientOptions, "baseUrl">): CatalogClient =>
  createApiClient<CatalogPaths>(baseUrl, options);

/**
 * Tạo client cho service content (media công khai, CMS).
 *
 * @param baseUrl - Gốc URL nội bộ của content.
 * @param options - Tuỳ chọn openapi-fetch.
 * @returns Client content có kiểu.
 */
export const createContentClient = (baseUrl: string, options?: Omit<ClientOptions, "baseUrl">): ContentClient =>
  createApiClient<ContentPaths>(baseUrl, options);

/**
 * Tạo client cho bff-admin; app admin chỉ gọi BFF này (spec §1.1).
 *
 * @param baseUrl - Gốc URL: rỗng ở trình duyệt (cùng origin), URL nội bộ của bff-admin khi gọi từ server Next.
 * @param options - Tuỳ chọn openapi-fetch (headers chuyển tiếp như `cookie`, `origin`, `accept-language`…).
 * @returns Client bff-admin có kiểu.
 */
export const createBffAdminClient = (baseUrl: string, options?: Omit<ClientOptions, "baseUrl">): BffAdminClient =>
  createApiClient<BffAdminPaths>(baseUrl, options);

/**
 * Tạo client cho bff-shop; app shop chỉ gọi BFF này (spec §1.1).
 *
 * @param baseUrl - Gốc URL: rỗng ở trình duyệt (cùng origin), URL nội bộ của bff-shop khi gọi từ server Next.
 * @param options - Tuỳ chọn openapi-fetch (headers chuyển tiếp như `cookie`, `origin`, `accept-language`…).
 * @returns Client bff-shop có kiểu.
 */
export const createBffShopClient = (baseUrl: string, options?: Omit<ClientOptions, "baseUrl">): BffShopClient =>
  createApiClient<BffShopPaths>(baseUrl, options);
