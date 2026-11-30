import { type NextRequest, NextResponse } from "next/server";
import { isSocialProvider, OAUTH_COOKIE, OAUTH_MAX_AGE, startOAuth } from "../../../../../lib/oauth";
import { seal, shopOrigin } from "../../../../../lib/session";

/**
 * Bắt đầu đăng nhập Google/Facebook (`GET /api/auth/oauth/<provider>?locale=`): sinh state + PKCE verifier, giữ trong cookie mã hóa
 * `httpOnly; Secure; SameSite=Lax` 10 phút, rồi chuyển trình duyệt sang trang đồng ý của provider.
 *
 * @param request - `?locale=` là locale trang khách đang xem (để quay về đúng ngôn ngữ).
 * @param context - `params.provider` là `google` hoặc `facebook`.
 * @returns 302 tới provider; 404 khi provider chưa bật.
 */
export async function GET(request: NextRequest, context: { params: Promise<{ provider: string }> }) {
  const { provider } = await context.params;
  if (!isSocialProvider(provider)) return NextResponse.json({ code: "not_found" }, { status: 404 });
  const locale = request.nextUrl.searchParams.get("locale") ?? "";
  const { flow, url } = startOAuth(provider, shopOrigin(request), /^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$/.test(locale) ? locale : "vi");
  const response = NextResponse.redirect(url, 302);
  response.cookies.set(OAUTH_COOKIE, seal(flow, OAUTH_COOKIE), { httpOnly: true, secure: true, sameSite: "lax", path: "/", maxAge: OAUTH_MAX_AGE });
  return response;
}
