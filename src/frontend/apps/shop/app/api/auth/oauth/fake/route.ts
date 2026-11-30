import { type NextRequest, NextResponse } from "next/server";
import { fakeCode, fakeOAuth } from "../../../../../lib/oauth";
import { shopOrigin } from "../../../../../lib/session";

const escape = (s: string) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);

/**
 * Trang provider giả cho dev/e2e (chỉ khi `SHOP_OAUTH_FAKE=1`): hỏi email, rồi chuyển về `redirect_uri` với code giả mang PKCE
 * challenge và `state` nhận được, như Google/Facebook làm sau khi khách đồng ý.
 *
 * @param request - Query của URL authorize (`redirect_uri`, `state`, `code_challenge`), thêm `email` khi khách đã nhập.
 * @returns Form nhập email; 303 về callback khi có email; 404 khi tắt; 400 khi `redirect_uri` không thuộc shop (chống open redirect).
 */
export async function GET(request: NextRequest) {
  if (!fakeOAuth()) return NextResponse.json({ code: "not_found" }, { status: 404 });
  const q = request.nextUrl.searchParams;
  const [redirectUri, state, challenge, email] = (["redirect_uri", "state", "code_challenge", "email"] as const).map((k) => q.get(k) ?? "") as [string, string, string, string];
  if (!redirectUri.startsWith(`${shopOrigin(request)}/api/auth/oauth/`)) return NextResponse.json({ code: "bad_redirect" }, { status: 400 });
  if (email) {
    const back = new URL(redirectUri);
    back.searchParams.set("code", fakeCode(email.trim().toLowerCase(), challenge));
    back.searchParams.set("state", state);
    return NextResponse.redirect(back, 303);
  }
  const hidden = [...q].map(([k, v]) => `<input type="hidden" name="${escape(k)}" value="${escape(v)}">`).join("");
  return new NextResponse(
    `<!doctype html><meta charset="utf-8"><title>Provider giả</title><form method="get"><p>Provider giả (dev) — email trả về:</p>` +
      `${hidden}<input name="email" type="email" required autofocus aria-label="Email"> <button>Đồng ý</button></form>`,
    { headers: { "content-type": "text/html; charset=utf-8" } },
  );
}
