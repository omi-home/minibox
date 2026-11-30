import { createCipheriv, createDecipheriv, randomBytes } from "node:crypto";
import type { NextRequest, NextResponse } from "next/server";

// ponytail: chép từ apps/admin/src/lib/session.ts (khác tên cookie/biến môi trường, thêm mfaRequired); tách package chung khi có BFF thứ ba.

/** Tên cookie phiên; tiền tố `__Host-` buộc `Secure`, `Path=/`, không `Domain` (cookie riêng của app shop). */
export const SESSION_COOKIE = "__Host-minibox_shop";

/**
 * Phiên BFF: cặp token identity trả về; chỉ nằm phía server, trình duyệt chỉ giữ bản mã hóa.
 * `mfaRequired` = mới qua mật khẩu mà tài khoản đã bật MFA: chỉ dùng được cho bước nhập mã, chưa coi là đã đăng nhập.
 */
export type Session = {
  accessToken: string;
  accessTokenExpiresAt: string;
  refreshToken: string;
  refreshTokenExpiresAt: string;
  authMethods: string[];
  mfaRequired: boolean;
};

function key(): Buffer {
  const k = Buffer.from(process.env.SHOP_SESSION_KEY ?? "", "base64");
  if (k.length !== 32) throw new Error("SHOP_SESSION_KEY phải là base64 của 32 byte");
  return k;
}

/**
 * Mã hóa phiên bằng AES-256-GCM (khóa `SHOP_SESSION_KEY`) để đặt vào cookie.
 *
 * @param session - Phiên cần mã hóa.
 * @returns Chuỗi base64url gồm iv, tag và bản mã.
 * @throws Error khi thiếu hoặc sai khóa.
 */
export function sealSession(session: Session): string {
  return seal(session, SESSION_COOKIE);
}

/**
 * Mã hóa dữ liệu bất kỳ cho một cookie bằng AES-256-GCM (khóa `SHOP_SESSION_KEY`); tên cookie làm AAD nên bản mã của cookie này
 * không dán được sang cookie khác.
 *
 * @param data - Dữ liệu tuần tự hóa được bằng JSON.
 * @param cookie - Tên cookie sẽ chứa bản mã.
 * @returns Chuỗi base64url gồm iv, tag và bản mã.
 * @throws Error khi thiếu hoặc sai khóa.
 */
export function seal(data: unknown, cookie: string): string {
  const iv = randomBytes(12);
  const cipher = createCipheriv("aes-256-gcm", key(), iv).setAAD(Buffer.from(cookie));
  const body = Buffer.concat([cipher.update(JSON.stringify(data), "utf8"), cipher.final()]);
  return Buffer.concat([iv, cipher.getAuthTag(), body]).toString("base64url");
}

/**
 * Giải mã giá trị do {@link seal} tạo.
 *
 * @param value - Giá trị cookie.
 * @param cookie - Tên cookie (AAD) lúc mã hóa.
 * @returns Dữ liệu; `undefined` nếu trống, bị sửa, sai cookie hoặc sai khóa.
 */
export function unseal<T>(value: string | undefined, cookie: string): T | undefined {
  if (!value) return undefined;
  try {
    const raw = Buffer.from(value, "base64url");
    const decipher = createDecipheriv("aes-256-gcm", key(), raw.subarray(0, 12)).setAAD(Buffer.from(cookie));
    decipher.setAuthTag(raw.subarray(12, 28));
    return JSON.parse(Buffer.concat([decipher.update(raw.subarray(28)), decipher.final()]).toString("utf8")) as T;
  } catch {
    return undefined;
  }
}

/**
 * Giải mã cookie phiên.
 *
 * @param value - Giá trị cookie.
 * @returns Phiên; `undefined` nếu không có cookie, bị sửa hoặc sai khóa.
 */
export function unsealSession(value: string | undefined): Session | undefined {
  return unseal<Session>(value, SESSION_COOKIE);
}

/**
 * Đọc phiên từ cookie của request.
 *
 * @param request - Request tới BFF.
 * @returns Phiên hợp lệ hoặc `undefined`.
 */
export function readSession(request: NextRequest): Session | undefined {
  return unsealSession(request.cookies.get(SESSION_COOKIE)?.value);
}

/**
 * Ghi cookie phiên `httpOnly; Secure; SameSite=Lax`, hết hạn cùng refresh token.
 *
 * @param response - Response cần gắn cookie.
 * @param session - Phiên mới.
 * @returns `response` để trả tiếp.
 */
export function writeSession(response: NextResponse, session: Session): NextResponse {
  response.cookies.set(SESSION_COOKIE, sealSession(session), {
    httpOnly: true,
    secure: true,
    sameSite: "lax",
    path: "/",
    expires: new Date(session.refreshTokenExpiresAt),
  });
  return response;
}

/**
 * Xóa cookie phiên.
 *
 * @param response - Response cần xóa cookie.
 * @returns `response` để trả tiếp.
 */
export function clearSession(response: NextResponse): NextResponse {
  response.cookies.set(SESSION_COOKIE, "", { httpOnly: true, secure: true, sameSite: "lax", path: "/", maxAge: 0 });
  return response;
}

/**
 * Chống CSRF cho Route Handler (spec §6.6): request ghi phải có `Origin` trùng origin của app shop.
 *
 * @param request - Request tới Route Handler.
 * @returns `true` nếu là GET/HEAD hoặc `Origin` khớp `SHOP_ORIGIN` (bỏ `/` cuối; rỗng thì dùng origin của request).
 */
export function sameOrigin(request: NextRequest): boolean {
  if (request.method === "GET" || request.method === "HEAD") return true;
  return request.headers.get("origin") === shopOrigin(request);
}

/**
 * Origin công khai của app shop (sau Caddy): `SHOP_ORIGIN` bỏ `/` cuối, rỗng thì dùng origin của request.
 *
 * @param request - Request tới Route Handler.
 * @returns Origin, ví dụ `https://minibox.vn`.
 */
export function shopOrigin(request: NextRequest): string {
  // `||`: Compose đặt chuỗi rỗng khi chưa cấu hình SHOP_PUBLIC_URL.
  return (process.env.SHOP_ORIGIN || request.nextUrl.origin).replace(/\/+$/, "");
}
