import { type NextRequest, NextResponse } from "next/server";
import { securityHeaders } from "./lib/security";

/** Tên cookie phiên do bff-admin đặt (mã hoá, Next không đọc được nội dung). */
const SESSION_COOKIE = "__Host-minibox_admin";

/** Phần phiên mà proxy cần để chọn trang: amr của phiên. */
type SessionState = { authMethods: string[] } | undefined;

/**
 * Chọn trang phải chuyển tới theo trạng thái phiên: chưa đăng nhập → `/login`, mới qua mật khẩu → `/mfa` (đăng ký hoặc
 * xác minh), đủ MFA thì không vào lại `/login`, `/mfa`. `/api/*` (bff-admin tự trả lỗi) và trang mẫu `/design` (Caddy
 * production chặn) không cần phiên nên không chuyển.
 *
 * @param path - Đường dẫn của request.
 * @param session - Phiên hiện tại (sau khi BFF làm mới).
 * @returns Đường dẫn cần chuyển tới, hoặc `undefined` nếu được vào.
 */
export function gate(path: string, session: SessionState): string | undefined {
  if (path.startsWith("/api/") || path === "/design") return undefined;
  const mfa = session?.authMethods.includes("mfa") ?? false;
  if (path === "/login") return mfa ? "/" : undefined;
  if (path === "/mfa") return !session ? "/login" : mfa ? "/" : undefined;
  return !session ? "/login" : mfa ? undefined : "/mfa";
}

/**
 * Lấy giá trị cookie phiên trong các header `Set-Cookie` của BFF.
 *
 * @param setCookies - Header `Set-Cookie` của response.
 * @returns Giá trị mới; `""` khi BFF xoá cookie; `undefined` khi BFF không đổi cookie.
 */
export function sessionCookieOf(setCookies: string[]): string | undefined {
  for (const header of setCookies) {
    const [pair = ""] = header.split(";");
    const at = pair.indexOf("=");
    if (pair.slice(0, at).trim() === SESSION_COOKIE) return /max-age=0|max-age=-/i.test(header) ? "" : pair.slice(at + 1).trim();
  }
  return undefined;
}

/**
 * Hỏi bff-admin phiên của request (BFF làm mới token nếu sắp hết hạn).
 *
 * @param request - Request tới app admin.
 * @param bff - URL nội bộ của bff-admin.
 * @returns `session` (`undefined` = chưa đăng nhập, `"unknown"` = BFF không trả lời) và các header `Set-Cookie` cần chuyển cho trình duyệt.
 */
async function askSession(request: NextRequest, bff: string): Promise<{ session: SessionState | "unknown"; setCookies: string[] }> {
  try {
    const response = await fetch(new URL("/api/session", bff), { headers: { cookie: request.headers.get("cookie") ?? "" }, cache: "no-store" });
    if (response.status >= 500) return { session: "unknown", setCookies: [] };
    return { session: response.ok ? ((await response.json()) as SessionState) : undefined, setCookies: response.headers.getSetCookie() };
  } catch {
    return { session: "unknown", setCookies: [] };
  }
}

/**
 * Trước mỗi trang: gắn header bảo mật với nonce CSP mới (đưa cả vào header request để Next gắn nonce cho script khi render);
 * hỏi bff-admin phiên (BFF có thể xoay token và trả cookie mới — chuyển cho trình duyệt và cho chính request này để Server
 * Component gọi BFF bằng cookie mới); rồi chuyển trang theo {@link gate}. BFF không trả lời thì không chuyển trang (trang tự báo
 * lỗi), tránh đăng xuất oan. Không có Caddy đứng trước (dev, e2e, compose CI) thì `/api/*` được chuyển thẳng tới bff-admin.
 *
 * @param request - Request tới app admin.
 * @returns Response tiếp tục xử lý, chuyển trang hoặc chuyển tiếp tới BFF.
 */
export async function proxy(request: NextRequest) {
  const path = request.nextUrl.pathname;
  const bff = process.env.BFF_ADMIN_URL;
  if (path.startsWith("/api/")) return bff ? NextResponse.rewrite(new URL(path + request.nextUrl.search, bff)) : NextResponse.next();
  const headers = securityHeaders(
    Buffer.from(crypto.getRandomValues(new Uint8Array(16))).toString("base64"),
    process.env.NODE_ENV === "development",
    path,
  );
  request.headers.set("content-security-policy", headers["Content-Security-Policy"]);
  const { session, setCookies } = path === "/design" || !bff ? { session: "unknown" as const, setCookies: [] } : await askSession(request, bff);
  const renewed = sessionCookieOf(setCookies);
  if (renewed) request.cookies.set(SESSION_COOKIE, renewed);
  else if (renewed === "") request.cookies.delete(SESSION_COOKIE);
  const target = session === "unknown" ? undefined : gate(path, session);
  const response = target ? NextResponse.redirect(new URL(target, request.url)) : NextResponse.next({ request: { headers: request.headers } });
  for (const cookie of setCookies) response.headers.append("set-cookie", cookie);
  for (const [name, value] of Object.entries(headers)) response.headers.set(name, value);
  return response;
}

/** Bỏ qua file tĩnh của Next và favicon (`app/icon.svg`), để khách chưa đăng nhập vẫn tải được. */
export const config = { matcher: ["/((?!_next/static|_next/image|favicon.ico|icon.svg).*)"] };
