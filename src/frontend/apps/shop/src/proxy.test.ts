// @vitest-environment node
import { NextRequest } from "next/server";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { proxy } from "./proxy";

const ORIGIN = "https://minibox.test";
const BFF = "http://bff-shop:8080";
const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
  vi.stubEnv("BFF_SHOP_URL", BFF);
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  fetchMock.mockReset();
});

test("không có Caddy: /api/* chuyển tới bff-shop giữ query", async () => {
  const response = await proxy(new NextRequest(`${ORIGIN}/api/auth/oauth/google?locale=en`));
  expect(response.headers.get("x-middleware-rewrite")).toBe(`${BFF}/api/auth/oauth/google?locale=en`);
});

test("khách chưa có cookie phiên: không gọi BFF", async () => {
  await proxy(new NextRequest(`${ORIGIN}/`));
  expect(fetchMock).not.toHaveBeenCalled();
});

test("BFF làm mới phiên: cookie mới tới trình duyệt và tới request của Server Component", async () => {
  fetchMock.mockResolvedValueOnce(
    new Response("{}", { headers: { "set-cookie": "__Host-minibox_shop=new; Path=/; HttpOnly; Secure; SameSite=Lax" } }),
  );
  const response = await proxy(new NextRequest(`${ORIGIN}/login`, { headers: { cookie: "__Host-minibox_shop=old; minibox_theme=dark" } }));
  expect(fetchMock.mock.calls[0]?.[1]?.headers).toEqual({ cookie: "__Host-minibox_shop=old; minibox_theme=dark" });
  expect(response.headers.getSetCookie()[0]).toContain("__Host-minibox_shop=new");
  expect(response.headers.get("x-middleware-request-cookie")).toContain("__Host-minibox_shop=new");
});

test("BFF không trả lời: đi tiếp, không đổi cookie", async () => {
  fetchMock.mockRejectedValueOnce(new Error("ECONNREFUSED"));
  const response = await proxy(new NextRequest(`${ORIGIN}/`, { headers: { cookie: "__Host-minibox_shop=old" } }));
  expect(response.headers.getSetCookie()).toEqual([]);
});
