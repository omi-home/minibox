// @vitest-environment node
import { randomBytes } from "node:crypto";
import { NextRequest } from "next/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { GET as callback } from "../app/api/auth/oauth/[provider]/callback/route";
import { GET as fake } from "../app/api/auth/oauth/fake/route";
import { GET as start } from "../app/api/auth/oauth/[provider]/route";
import { LINK_COOKIE, type OAuthFlow, OAUTH_COOKIE, pkceChallenge, type SocialLink } from "./oauth";
import { SESSION_COOKIE, seal, unseal, unsealSession } from "./session";

const ORIGIN = "https://minibox.test";
const fetchMock = vi.fn<typeof fetch>();

const cookieOf = (res: Response, name: string) => res.headers.getSetCookie().find((c) => c.startsWith(`${name}=`)) ?? "";
const valueOf = (res: Response, name: string) => cookieOf(res, name).match(new RegExp(`${name}=([^;]*)`))?.[1];
const params = (provider: string) => ({ params: Promise.resolve({ provider }) });

const begin = async (provider = "google", query = "") => {
  const res = await start(new NextRequest(`${ORIGIN}/api/auth/oauth/${provider}${query}`), params(provider));
  return { res, flow: unseal<OAuthFlow>(valueOf(res, OAUTH_COOKIE), OAUTH_COOKIE) };
};

const back = (provider: string, query: string, flow?: OAuthFlow) => {
  const headers = new Headers(flow ? { cookie: `${OAUTH_COOKIE}=${seal(flow, OAUTH_COOKIE)}` } : {});
  return callback(new NextRequest(`${ORIGIN}/api/auth/oauth/${provider}/callback?${query}`, { headers }), params(provider));
};

const tokens = { accessToken: "a", accessTokenExpiresAt: new Date(Date.now() + 3e5).toISOString(), refreshToken: "r",
  refreshTokenExpiresAt: new Date(Date.now() + 864e5).toISOString(), authMethods: ["google"], mfaRequired: false };

beforeEach(() => {
  vi.stubEnv("SHOP_SESSION_KEY", randomBytes(32).toString("base64"));
  vi.stubEnv("IDENTITY_URL", "http://identity:8080");
  vi.stubEnv("SHOP_ORIGIN", ORIGIN);
  vi.stubEnv("SHOP_OAUTH_GOOGLE_CLIENT_ID", "google-client");
  vi.stubEnv("SHOP_OAUTH_FAKE", "");
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  fetchMock.mockReset();
});

test("ac248_1 bắt đầu: chuyển sang Google với PKCE S256 + state, verifier chỉ nằm trong cookie mã hoá httpOnly; Secure; SameSite=Lax", async () => {
  const { res, flow } = await begin("google", "?locale=en");
  expect(res.status).toBe(302);
  const url = new URL(res.headers.get("location") ?? "");
  expect(url.origin + url.pathname).toBe("https://accounts.google.com/o/oauth2/v2/auth");
  expect(Object.fromEntries(url.searchParams)).toEqual({
    client_id: "google-client", redirect_uri: `${ORIGIN}/api/auth/oauth/google/callback`, response_type: "code", scope: "openid email",
    state: flow?.state, code_challenge: pkceChallenge(flow?.verifier ?? ""), code_challenge_method: "S256",
  });
  expect(flow).toMatchObject({ provider: "google", locale: "en" });
  expect(flow?.verifier).toMatch(/^[A-Za-z0-9_-]{43}$/);
  expect(res.headers.get("location")).not.toContain(flow?.verifier);
  expect(cookieOf(res, OAUTH_COOKIE)).toMatch(/HttpOnly/i);
  expect(cookieOf(res, OAUTH_COOKIE)).toMatch(/Secure/i);
  expect(cookieOf(res, OAUTH_COOKIE)).toMatch(/SameSite=lax/i);
});

test("ac248_1 provider chuyển về: gửi code + verifier cho identity, ghi cookie phiên, về trang chủ đúng locale, xoá cookie luồng", async () => {
  const { flow } = await begin("google", "?locale=en");
  fetchMock.mockResolvedValueOnce(Response.json(tokens));
  const res = await back("google", `code=c0de&state=${flow!.state}`, flow);
  expect(res.status).toBe(303);
  expect(res.headers.get("location")).toBe(`${ORIGIN}/en`);
  const req = fetchMock.mock.calls[0]![0] as Request;
  expect(req.url).toBe("http://identity:8080/auth/social/login");
  expect(await req.json()).toEqual({ provider: "google", code: "c0de", codeVerifier: flow!.verifier, redirectUri: `${ORIGIN}/api/auth/oauth/google/callback` });
  expect(unsealSession(valueOf(res, SESSION_COOKIE))?.refreshToken).toBe("r");
  expect(cookieOf(res, OAUTH_COOKIE)).toMatch(/Max-Age=0/i);
});

test("callback từ chối khi state lệch, thiếu cookie hoặc khác provider (không gọi identity); khách từ chối → oauth_denied", async () => {
  const { flow } = await begin();
  for (const res of [await back("google", "code=c&state=khac", flow), await back("google", `code=c&state=${flow!.state}`), await back("facebook", `code=c&state=${flow!.state}`, flow)])
    expect(res.headers.get("location")).toBe(`${ORIGIN}/dang-nhap?loi=oauth_state`);
  expect((await back("google", `error=access_denied&state=${flow!.state}`, flow)).headers.get("location")).toBe(`${ORIGIN}/dang-nhap?loi=oauth_denied`);
  expect(fetchMock).not.toHaveBeenCalled();
});

test("ac248_2 email đã có tài khoản: identity 409 kèm link token → trang liên kết, token chỉ nằm trong cookie mã hoá, không ghi phiên", async () => {
  const { flow } = await begin("google", "?locale=en");
  fetchMock.mockResolvedValueOnce(Response.json({ code: "Identity.SocialEmailTaken", details: ["link-tok"] }, { status: 409 }));
  const res = await back("google", `code=c&state=${flow!.state}`, flow);
  expect(res.headers.get("location")).toBe(`${ORIGIN}/en/dang-nhap/lien-ket`);
  expect(unseal<SocialLink>(valueOf(res, LINK_COOKIE), LINK_COOKIE)).toEqual({ token: "link-tok", provider: "google" });
  expect(cookieOf(res, LINK_COOKIE)).toMatch(/HttpOnly/i);
  expect(cookieOf(res, LINK_COOKIE)).not.toContain("link-tok");
  expect(cookieOf(res, SESSION_COOKIE)).toBe("");

  // Không có link token (identity cũ): về trang đăng nhập kèm mã lỗi như trước.
  const { flow: again } = await begin();
  fetchMock.mockResolvedValueOnce(Response.json({ code: "Identity.SocialEmailTaken" }, { status: 409 }));
  expect((await back("google", `code=c&state=${again!.state}`, again)).headers.get("location")).toBe(`${ORIGIN}/dang-nhap?loi=Identity.SocialEmailTaken`);
});

test("provider chưa cấu hình client id → 404; provider giả chỉ khi SHOP_OAUTH_FAKE=1 và chỉ chuyển về callback của shop", async () => {
  expect((await begin("facebook")).res.status).toBe(404);
  const authorize = (q: string) => fake(new NextRequest(`${ORIGIN}/api/auth/oauth/fake?${q}`));
  expect((await authorize("")).status).toBe(404);

  vi.stubEnv("SHOP_OAUTH_FAKE", "1");
  const { res } = await begin("facebook");
  const url = new URL(res.headers.get("location") ?? "");
  expect(url.origin + url.pathname).toBe(`${ORIGIN}/api/auth/oauth/fake`);
  expect((await authorize("redirect_uri=https://evil.test/cb&email=a@b.vn")).status).toBe(400);
  const done = await authorize(`${url.searchParams}&email=Lan@B.vn`);
  const to = new URL(done.headers.get("location") ?? "");
  expect(to.pathname).toBe("/api/auth/oauth/facebook/callback");
  expect(to.searchParams.get("state")).toBe(url.searchParams.get("state"));
  const code = JSON.parse(Buffer.from(to.searchParams.get("code")!.slice(5), "base64url").toString());
  expect(code).toEqual({ Subject: "fake-lan@b.vn", Email: "lan@b.vn", EmailVerified: true, Challenge: url.searchParams.get("code_challenge") });
});
