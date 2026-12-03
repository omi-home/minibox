import { type NextRequest, NextResponse } from "next/server";

/** Tên cookie phiên do bff-shop đặt (mã hoá, Next không đọc được nội dung). */
const SESSION_COOKIE = "__Host-minibox_shop";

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
 * Trước mỗi trang của khách có cookie phiên: hỏi bff-shop `GET /api/session` để BFF làm mới token sắp hết hạn, rồi chuyển cookie
 * mới cho trình duyệt và cho chính request này (Server Component gọi BFF bằng cookie mới; nếu không, các lần gọi sau dùng lại
 * refresh token đã xoay và identity thu hồi cả phiên). Khách chưa đăng nhập không tốn lần gọi nào. BFF không trả lời thì đi tiếp
 * với cookie cũ. Không có Caddy đứng trước (dev, e2e, compose CI) thì `/api/*` được chuyển thẳng tới bff-shop.
 *
 * @param request - Request tới app shop.
 * @returns Response tiếp tục xử lý hoặc chuyển tiếp tới BFF.
 */
export async function proxy(request: NextRequest) {
  const path = request.nextUrl.pathname;
  const bff = process.env.BFF_SHOP_URL;
  if (path.startsWith("/api/")) return bff ? NextResponse.rewrite(new URL(path + request.nextUrl.search, bff)) : NextResponse.next();
  if (!bff || !request.cookies.has(SESSION_COOKIE)) return NextResponse.next();
  let setCookies: string[] = [];
  try {
    const response = await fetch(new URL("/api/session", bff), { headers: { cookie: request.headers.get("cookie") ?? "" }, cache: "no-store" });
    setCookies = response.headers.getSetCookie();
  } catch {
    // BFF không trả lời: trang tự hiển thị như khách chưa đăng nhập.
  }
  const renewed = sessionCookieOf(setCookies);
  if (renewed) request.cookies.set(SESSION_COOKIE, renewed);
  else if (renewed === "") request.cookies.delete(SESSION_COOKIE);
  const response = NextResponse.next({ request: { headers: request.headers } });
  for (const cookie of setCookies) response.headers.append("set-cookie", cookie);
  return response;
}

/** Bỏ qua file tĩnh của Next và favicon (`app/icon.svg`), để khách chưa đăng nhập vẫn tải được. */
export const config = { matcher: ["/((?!_next/static|_next/image|favicon.ico|icon.svg).*)"] };
