import { createHash, randomBytes, timingSafeEqual } from "node:crypto";
import type { NextRequest, NextResponse } from "next/server";
import { seal, unseal } from "@/lib/session";

/** Provider đăng nhập xã hội mà BFF biết (spec §3.3). */
export type SocialProvider = "google" | "facebook";

/** Tên cookie giữ state + PKCE verifier giữa lúc chuyển sang provider và lúc provider chuyển về (10 phút). */
export const OAUTH_COOKIE = "__Host-minibox_oauth";

/** Thời hạn cookie {@link OAUTH_COOKIE} (giây). */
export const OAUTH_MAX_AGE = 600;

/** Dữ liệu trong cookie {@link OAUTH_COOKIE}: provider đang chạy, state chống CSRF, PKCE verifier và locale để quay về đúng trang. */
export type OAuthFlow = { provider: SocialProvider; state: string; verifier: string; locale: string };

/** Tên cookie giữ yêu cầu liên kết khi email của provider đã có tài khoản (spec §3.3), sống bằng hạn yêu cầu bên identity (10 phút). */
export const LINK_COOKIE = "__Host-minibox_link";

/** Yêu cầu liên kết đang chờ xác minh: link token identity cấp (không bao giờ tới trình duyệt dạng rõ) và provider để hiển thị. */
export type SocialLink = { token: string; provider: SocialProvider };

/**
 * Ghi cookie yêu cầu liên kết (mã hóa, `httpOnly; Secure; SameSite=Lax`, 10 phút).
 *
 * @param response - Response cần gắn cookie.
 * @param link - Yêu cầu liên kết.
 * @returns `response` để trả tiếp.
 */
export const writeLink = (response: NextResponse, link: SocialLink): NextResponse => {
  response.cookies.set(LINK_COOKIE, seal(link, LINK_COOKIE), { httpOnly: true, secure: true, sameSite: "lax", path: "/", maxAge: OAUTH_MAX_AGE });
  return response;
};

/**
 * Xóa cookie yêu cầu liên kết (đã liên kết xong).
 *
 * @param response - Response cần xóa cookie.
 * @returns `response` để trả tiếp.
 */
export const clearLink = (response: NextResponse): NextResponse => {
  response.cookies.set(LINK_COOKIE, "", { httpOnly: true, secure: true, sameSite: "lax", path: "/", maxAge: 0 });
  return response;
};

/**
 * Đọc yêu cầu liên kết từ cookie.
 *
 * @param value - Giá trị cookie {@link LINK_COOKIE}.
 * @returns Yêu cầu, hoặc `undefined` nếu không có/bị sửa.
 */
export const unsealLink = (value: string | undefined): SocialLink | undefined => unseal<SocialLink>(value, LINK_COOKIE);

/**
 * Đọc yêu cầu liên kết từ request tới BFF.
 *
 * @param request - Request.
 * @returns Yêu cầu, hoặc `undefined`.
 */
export const readLink = (request: NextRequest): SocialLink | undefined => unsealLink(request.cookies.get(LINK_COOKIE)?.value);

const ENDPOINTS: Record<SocialProvider, { authorize: string; scope: string }> = {
  google: { authorize: "https://accounts.google.com/o/oauth2/v2/auth", scope: "openid email" },
  facebook: { authorize: "https://www.facebook.com/v21.0/dialog/oauth", scope: "email" },
};

const clientId = (p: SocialProvider) => process.env[`SHOP_OAUTH_${p.toUpperCase()}_CLIENT_ID`] ?? "";

/**
 * Chế độ provider giả cho dev/e2e (`SHOP_OAUTH_FAKE=1`): trang `/api/auth/oauth/fake` đóng vai provider; identity phải bật provider
 * `fake` (production của identity từ chối khởi động với fake, nên code giả vô dụng ở đó).
 *
 * @returns `true` khi bật.
 */
export const fakeOAuth = (): boolean => process.env.SHOP_OAUTH_FAKE === "1";

/**
 * Provider đang bật: có client id cấu hình (`SHOP_OAUTH_GOOGLE_CLIENT_ID`, `SHOP_OAUTH_FACEBOOK_CLIENT_ID`), hoặc mọi provider khi {@link fakeOAuth}.
 *
 * @returns Danh sách provider theo thứ tự hiển thị.
 */
export const socialProviders = (): SocialProvider[] => (["google", "facebook"] as const).filter((p) => fakeOAuth() || clientId(p));

/**
 * Kiểm chuỗi trên URL là provider đang bật.
 *
 * @param value - Đoạn `[provider]` của URL.
 * @returns `true` nếu là provider đang bật.
 */
export const isSocialProvider = (value: string): value is SocialProvider => (socialProviders() as string[]).includes(value);

const b64url = (b: Buffer) => b.toString("base64url");

/**
 * Tính PKCE code challenge S256 (RFC 7636).
 *
 * @param verifier - Code verifier.
 * @returns base64url(SHA-256(verifier)).
 */
export const pkceChallenge = (verifier: string): string => b64url(createHash("sha256").update(verifier, "ascii").digest());

/**
 * Bắt đầu luồng: sinh state và PKCE verifier mới, dựng URL authorize của provider.
 *
 * @param provider - Provider đang bật.
 * @param origin - Origin công khai của shop (để dựng redirect URI).
 * @param locale - Locale trang khách đang xem.
 * @returns `flow` để niêm phong vào cookie và `url` để chuyển hướng trình duyệt.
 */
export const startOAuth = (provider: SocialProvider, origin: string, locale: string): { flow: OAuthFlow; url: string } => {
  const flow: OAuthFlow = { provider, state: b64url(randomBytes(16)), verifier: b64url(randomBytes(32)), locale };
  const url = new URL(fakeOAuth() ? `${origin}/api/auth/oauth/fake` : ENDPOINTS[provider].authorize);
  for (const [k, v] of Object.entries({
    client_id: fakeOAuth() ? "fake" : clientId(provider),
    redirect_uri: redirectUri(provider, origin),
    response_type: "code",
    scope: ENDPOINTS[provider].scope,
    state: flow.state,
    code_challenge: pkceChallenge(flow.verifier),
    code_challenge_method: "S256",
  }))
    url.searchParams.set(k, v);
  return { flow, url: url.toString() };
};

/**
 * Redirect URI đăng ký với provider: `<origin>/api/auth/oauth/<provider>/callback`.
 *
 * @param provider - Provider.
 * @param origin - Origin công khai của shop.
 * @returns URI tuyệt đối.
 */
export const redirectUri = (provider: SocialProvider, origin: string): string => `${origin}/api/auth/oauth/${provider}/callback`;

/**
 * So state provider trả về với state trong cookie, thời gian không đổi.
 *
 * @param expected - State trong cookie.
 * @param actual - State trên URL callback.
 * @returns `true` nếu khớp.
 */
export const sameState = (expected: string, actual: string | null): boolean => {
  if (!actual) return false;
  const [a, b] = [Buffer.from(expected), Buffer.from(actual)];
  return a.length === b.length && timingSafeEqual(a, b);
};

/**
 * Dựng code giả theo đúng định dạng của `FakeExternalIdentityProvider` bên identity (JSON PascalCase, base64url, tiền tố `fake.`).
 *
 * @param email - Email khách nhập ở trang provider giả; subject = `fake-<email>`.
 * @param challenge - PKCE code challenge nhận từ URL authorize.
 * @returns Code giả.
 */
export const fakeCode = (email: string, challenge: string): string =>
  "fake." + b64url(Buffer.from(JSON.stringify({ Subject: `fake-${email}`, Email: email, EmailVerified: true, Challenge: challenge })));
