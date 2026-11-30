import { type NextRequest, NextResponse } from "next/server";
import { identity } from "../../../../../../lib/identity";
import { type OAuthFlow, OAUTH_COOKIE, redirectUri, sameState, writeLink } from "../../../../../../lib/oauth";
import { localePath } from "../../../../../../lib/seo";
import { shopOrigin, unseal, writeSession } from "../../../../../../lib/session";

/**
 * Provider chuyển về sau khi khách đồng ý (`GET /api/auth/oauth/<provider>/callback?code=&state=`): kiểm state với cookie, gửi code +
 * PKCE verifier cho identity xác minh, ghi cookie phiên rồi về trang chủ (hoặc bước nhập mã MFA). Cookie luồng bị xóa trong mọi trường hợp.
 *
 * @param request - Query `code`, `state` (hoặc `error` khi khách từ chối) do provider gắn.
 * @param context - `params.provider` là provider của luồng.
 * @returns 303 tới trang chủ/MFA; email đã có tài khoản thì 303 tới `/dang-nhap/lien-ket` kèm cookie yêu cầu liên kết; lỗi khác thì 303 về `/dang-nhap?loi=<mã>` (`oauth_state` khi cookie/state không khớp hoặc hết hạn,
 * `oauth_denied` khi khách từ chối, còn lại mã lỗi của identity như `Identity.SocialEmailTaken`).
 */
export async function GET(request: NextRequest, context: { params: Promise<{ provider: string }> }) {
  const { provider } = await context.params;
  const origin = shopOrigin(request);
  const flow = unseal<OAuthFlow>(request.cookies.get(OAUTH_COOKIE)?.value, OAUTH_COOKIE);
  const locale = flow?.locale ?? "vi";
  const go = (path: string) => {
    const response = NextResponse.redirect(new URL(localePath(locale, path), origin), 303);
    response.cookies.set(OAUTH_COOKIE, "", { httpOnly: true, secure: true, sameSite: "lax", path: "/", maxAge: 0 });
    return response;
  };
  const fail = (code: string) => go(`/dang-nhap?loi=${encodeURIComponent(code)}`);

  const query = request.nextUrl.searchParams;
  if (!flow || flow.provider !== provider || !sameState(flow.state, query.get("state"))) return fail("oauth_state");
  const code = query.get("code");
  if (!code) return fail("oauth_denied");
  const result = await identity().POST("/auth/social/login", {
    body: { provider, code, codeVerifier: flow.verifier, redirectUri: redirectUri(flow.provider, origin) },
  });
  if (!result.data) {
    const { code: error, details } = (result.error ?? {}) as { code?: unknown; details?: unknown };
    // Email đã có tài khoản: không tự gộp (spec §3.3); giữ link token trong cookie mã hóa rồi sang trang xác minh để liên kết.
    const linkToken = Array.isArray(details) ? details[0] : undefined;
    if (error === "Identity.SocialEmailTaken" && typeof linkToken === "string") return writeLink(go("/dang-nhap/lien-ket"), { token: linkToken, provider: flow.provider });
    return fail(typeof error === "string" ? error : "unknown");
  }
  const mfaRequired = result.data.mfaRequired === true;
  return writeSession(go(mfaRequired ? "/dang-nhap/xac-thuc" : "/"), { ...result.data, mfaRequired });
}
