// @vitest-environment node
import { randomBytes } from "node:crypto";
import { NextRequest } from "next/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { POST } from "../app/api/auth/[action]/route";
import { signedIn } from "./identity";
import { type Session, SESSION_COOKIE, sealSession, unsealSession } from "./session";

const ORIGIN = "https://minibox.test";

const tokens = (suffix: string, extra: Partial<Session> = {}): Session => ({
  accessToken: `access-${suffix}`,
  accessTokenExpiresAt: new Date(Date.now() + 300_000).toISOString(),
  refreshToken: `refresh-${suffix}`,
  refreshTokenExpiresAt: new Date(Date.now() + 30 * 86_400_000).toISOString(),
  authMethods: ["pwd"],
  mfaRequired: false,
  ...extra,
});

const post = (action: string, init: { body?: unknown; origin?: string; session?: Session; xff?: string } = {}) => {
  const headers = new Headers({ "content-type": "application/json", origin: init.origin ?? ORIGIN });
  if (init.session) headers.set("cookie", `${SESSION_COOKIE}=${sealSession(init.session)}`);
  if (init.xff) headers.set("x-forwarded-for", init.xff);
  return POST(new NextRequest(`${ORIGIN}/api/auth/${action}`, { method: "POST", headers, body: JSON.stringify(init.body ?? {}) }), {
    params: Promise.resolve({ action }),
  });
};

const cookieSession = (res: Response) => unsealSession(res.headers.get("set-cookie")?.match(new RegExp(`${SESSION_COOKIE}=([^;]*)`))?.[1]);

const fetchMock = vi.fn<typeof fetch>();
const call = (i: number) => (fetchMock.mock.calls[i]?.[0] as Request | undefined) ?? expect.unreachable(`identity chưa được gọi lần ${i + 1}`);

beforeEach(() => {
  vi.stubEnv("SHOP_SESSION_KEY", randomBytes(32).toString("base64"));
  vi.stubEnv("IDENTITY_URL", "http://identity:8080");
  vi.stubEnv("SHOP_ORIGIN", ORIGIN);
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  fetchMock.mockReset();
});

test("ac247_1 đăng ký chuyển email/username/mật khẩu sang identity, IP lấy từ X-Forwarded-For (phần tử cuối) chứ không từ body", async () => {
  fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
  const res = await post("register", { body: { email: "khach@minibox.vn", username: "", password: "Mat-khau-du-dai-1", ip: "6.6.6.6" }, xff: "1.1.1.1, 203.0.113.9" });
  expect(res.status).toBe(204);
  const req = call(0);
  expect(req.url).toBe("http://identity:8080/auth/register");
  expect(req.headers.get("idempotency-key")).toBeTruthy();
  expect(await req.json()).toEqual({ email: "khach@minibox.vn", username: null, password: "Mat-khau-du-dai-1", ip: "203.0.113.9" });
});

test("ac247_1 lỗi của identity trả về trình duyệt dạng { code }, không lộ chi tiết", async () => {
  fetchMock.mockResolvedValueOnce(Response.json({ title: "x", code: "Identity.PasswordTooShort", detail: "nội bộ" }, { status: 400 }));
  const res = await post("register", { body: { email: "a@b.vn", password: "ngan" } });
  expect(res.status).toBe(400);
  expect(await res.json()).toEqual({ code: "Identity.PasswordTooShort" });
});

test("ac247_2 xác minh email bằng token của link hoặc email + mã", async () => {
  fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
  expect((await post("verify-email", { body: { token: "tok" } })).status).toBe(204);
  expect(await call(0).json()).toEqual({ email: null, code: null, token: "tok" });
  expect((await post("verify-email", { body: { email: "a@b.vn", code: "123456" } })).status).toBe(204);
  expect(await call(1).json()).toEqual({ email: "a@b.vn", code: "123456", token: null });
});

test("đăng nhập khách chưa bật MFA: cookie phiên httpOnly; Secure; SameSite=Lax, thân response không có token", async () => {
  fetchMock.mockResolvedValueOnce(Response.json(tokens("pwd")));
  const res = await post("login", { body: { identifier: "khach@minibox.vn", password: "x" } });
  expect(res.status).toBe(200);
  const setCookie = res.headers.get("set-cookie") ?? "";
  expect(setCookie).toMatch(/HttpOnly/i);
  expect(setCookie).toMatch(/Secure/i);
  expect(setCookie).toMatch(/SameSite=Lax/i);
  const body = await res.text();
  expect(JSON.parse(body)).toEqual({ mfaRequired: false });
  expect(body).not.toContain("access-");
  expect(signedIn(cookieSession(res))).toBe(true);
});

test("ac247_4 khách đã bật MFA: đăng nhập mật khẩu chỉ cho phiên chờ MFA (chưa đăng nhập, 247.18); nhập mã đúng mới đủ phiên", async () => {
  fetchMock.mockResolvedValueOnce(Response.json(tokens("pwd", { mfaRequired: true })));
  const login = await post("login", { body: { identifier: "khach@minibox.vn", password: "x" } });
  expect(await login.json()).toEqual({ mfaRequired: true });
  const pending = cookieSession(login);
  expect(pending?.mfaRequired).toBe(true);
  expect(signedIn(pending)).toBe(false);

  fetchMock.mockResolvedValueOnce(Response.json(tokens("mfa", { authMethods: ["pwd", "mfa"] })));
  const mfa = await post("mfa", { body: { code: "123456" }, session: pending });
  expect(await mfa.json()).toEqual({ mfaRequired: false });
  const verify = call(1);
  expect(verify.url).toBe("http://identity:8080/auth/mfa/verify");
  expect(verify.headers.get("authorization")).toBe("Bearer access-pwd");
  expect(await verify.json()).toEqual({ code: "123456", refreshToken: "refresh-pwd" });
  expect(signedIn(cookieSession(mfa))).toBe(true);
});

test("ac247_4 nhập mã MFA khi chưa có phiên → 401, không gọi identity", async () => {
  const res = await post("mfa", { body: { code: "123456" } });
  expect(res.status).toBe(401);
  expect(fetchMock).not.toHaveBeenCalled();
});

test("ac247_5 quên mật khẩu (IP từ header) và đặt lại bằng token của link", async () => {
  fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
  expect((await post("forgot-password", { body: { email: "a@b.vn" }, xff: "203.0.113.9" })).status).toBe(204);
  expect(await call(0).json()).toEqual({ email: "a@b.vn", ip: "203.0.113.9" });
  expect((await post("reset-password", { body: { token: "tok", password: "Mat-khau-moi-12" } })).status).toBe(204);
  expect(await call(1).json()).toEqual({ token: "tok", password: "Mat-khau-moi-12" });
});

test("đăng xuất thu hồi refresh token ở identity và xoá cookie", async () => {
  fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
  const res = await post("logout", { session: tokens("pwd") });
  expect(res.status).toBe(204);
  expect(await call(0).json()).toEqual({ refreshToken: "refresh-pwd" });
  expect(res.headers.get("set-cookie")).toMatch(new RegExp(`${SESSION_COOKIE}=;`));
});

test("chống CSRF: sai Origin → 403; thao tác lạ (kể cả tên thuộc tính Object) → 404; không gọi identity", async () => {
  expect((await post("login", { origin: "https://evil.test" })).status).toBe(403);
  expect((await post("constructor")).status).toBe(404);
  expect((await post("khong-co")).status).toBe(404);
  expect(fetchMock).not.toHaveBeenCalled();
});
