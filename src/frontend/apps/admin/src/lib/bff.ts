import { type BffAdminClient, type BffAdminComponents, createBffAdminClient } from "@minibox/api-clients";
import { headers } from "next/headers";
import { cache } from "react";

/** Phiên do bff-admin trả (`GET /api/session`): amr và mã quyền theo phạm vi; token không bao giờ tới Next. */
export type Session = BffAdminComponents["schemas"]["Session"];

/** Dữ liệu giao diện theo locale của request (`GET /api/ui`). */
export type Ui = BffAdminComponents["schemas"]["Ui"];

/** Header của request trình duyệt chuyển tiếp sang BFF: phiên, ngôn ngữ, origin (BFF kiểm Origin ở request ghi). */
const FORWARDED_HEADERS = ["cookie", "accept-language", "origin"];

/**
 * URL nội bộ của bff-admin.
 *
 * @returns `BFF_ADMIN_URL`.
 * @throws Error khi thiếu `BFF_ADMIN_URL`.
 */
export function bffUrl(): string {
  const url = process.env.BFF_ADMIN_URL;
  if (!url) throw new Error("Thiếu BFF_ADMIN_URL");
  return url;
}

/**
 * Client bff-admin cho Server Component/Action: gọi qua mạng nội bộ, chuyển tiếp cookie phiên, `Accept-Language` và `Origin`
 * của request hiện tại; không cache (dữ liệu theo người dùng).
 *
 * @returns Client có kiểu sinh từ `contracts/openapi/bff-admin.yaml`.
 */
export async function bff(): Promise<BffAdminClient> {
  const incoming = await headers();
  const forwarded = Object.fromEntries(FORWARDED_HEADERS.flatMap((name) => (incoming.get(name) ? [[name, incoming.get(name)!]] : [])));
  return createBffAdminClient(bffUrl(), { headers: forwarded, fetch: (request) => fetch(request, { cache: "no-store" }) });
}

/**
 * Phiên của request (một lần gọi BFF mỗi lần render).
 *
 * @returns Phiên; `undefined` khi chưa đăng nhập hoặc BFF lỗi.
 */
export const currentSession = cache(async (): Promise<Session | undefined> => (await (await bff()).GET("/api/session").catch(() => undefined))?.data);

/** Giao diện khi BFF lỗi: chỉ tiếng Việt, chuỗi mặc định trong code. */
const FALLBACK_UI: Ui = { locale: "vi", locales: [{ code: "vi", name: "Tiếng Việt" }], messages: {} };

/**
 * Locale, các locale đang bật và chuỗi namespace `admin` của request (một lần gọi BFF mỗi lần render).
 *
 * @returns Dữ liệu giao diện; BFF lỗi thì {@link FALLBACK_UI}.
 */
export const currentUi = cache(async (): Promise<Ui> => (await (await bff()).GET("/api/ui").catch(() => undefined))?.data ?? FALLBACK_UI);
