// @vitest-environment node
import { NextRequest } from "next/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { proxy, sessionCookieOf } from "./proxy";

const ORIGIN = "https://admin.minibox.test";
const BFF = "http://bff-admin:8080";
const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
  vi.stubEnv("BFF_ADMIN_URL", BFF);
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  fetchMock.mockReset();
});

const page = (path: string, cookie = "__Host-minibox_admin=old") => new NextRequest(ORIGIN + path, { headers: { cookie } });
const session = (authMethods: string[], setCookie?: string) =>
  new Response(JSON.stringify({ authMethods, permissions: {} }), {
    headers: { "content-type": "application/json", ...(setCookie ? { "set-cookie": setCookie } : {}) },
  });
const location = (response: Response) => response.headers.get("location")?.replace(ORIGIN, "") ?? null;

test("ac208_1 proxy dẫn trang theo phiên bff-admin trả: chưa đăng nhập → /login, mới qua mật khẩu → /mfa, đủ MFA không vào lại /login", async () => {
  const go = async (path: string, response: Response) => {
    fetchMock.mockResolvedValueOnce(response);
    return location(await proxy(page(path)));
  };
  const anonymous = () => Response.json({ code: "unauthenticated" }, { status: 401 });
  expect(await go("/", anonymous())).toBe("/login");
  expect(await go("/orders", anonymous())).toBe("/login");
  expect(await go("/mfa", anonymous())).toBe("/login");
  expect(await go("/login", anonymous())).toBeNull();
  expect(await go("/", session(["pwd"]))).toBe("/mfa");
  expect(await go("/mfa", session(["pwd"]))).toBeNull();
  expect(await go("/", session(["pwd", "mfa"]))).toBeNull();
  expect(await go("/login", session(["pwd", "mfa"]))).toBe("/");
  expect(await go("/mfa", session(["pwd", "mfa"]))).toBe("/");
  const [url, init] = fetchMock.mock.calls[0]!;
  expect(String(url)).toBe(`${BFF}/api/session`);
  expect(new Headers(init?.headers).get("cookie")).toBe("__Host-minibox_admin=old");
});

test("ac208_1 BFF xoay token: cookie mới chuyển cho trình duyệt và cho Server Component của chính request", async () => {
  fetchMock.mockResolvedValueOnce(session(["pwd", "mfa"], "__Host-minibox_admin=new; Path=/; HttpOnly; Secure; SameSite=Lax"));
  const response = await proxy(page("/"));
  expect(response.headers.get("set-cookie")).toContain("__Host-minibox_admin=new");
  // Next chuyển header request đã sửa cho phần render qua x-middleware-request-*.
  expect(response.headers.get("x-middleware-request-cookie")).toContain("__Host-minibox_admin=new");
});

test("208.1 bff-admin lỗi mạng/5xx thì không chuyển trang (không đăng xuất oan)", async () => {
  fetchMock.mockRejectedValueOnce(new TypeError("fetch failed"));
  expect(location(await proxy(page("/")))).toBeNull();
  fetchMock.mockResolvedValueOnce(Response.json({ code: "internal" }, { status: 503 }));
  expect(location(await proxy(page("/")))).toBeNull();
});

test("Không có Caddy: /api/* chuyển thẳng tới bff-admin, không hỏi phiên", async () => {
  const response = await proxy(new NextRequest(`${ORIGIN}/api/settings/translations?namespace=admin`));
  expect(response.headers.get("x-middleware-rewrite")).toBe(`${BFF}/api/settings/translations?namespace=admin`);
  expect(fetchMock).not.toHaveBeenCalled();
});

test("sessionCookieOf đọc cookie phiên mới, nhận ra cookie bị xoá, bỏ qua cookie khác", () => {
  expect(sessionCookieOf(["a=1", "__Host-minibox_admin=v.x=; Path=/"])).toBe("v.x=");
  expect(sessionCookieOf(["__Host-minibox_admin=; Path=/; Max-Age=0"])).toBe("");
  expect(sessionCookieOf(["other=1"])).toBeUndefined();
});
