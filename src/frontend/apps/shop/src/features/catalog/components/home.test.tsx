import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { Storefront } from "@/lib/bff";
import { STORE_TEXT } from "@/lib/store-copy";
import { Home } from "./home";

const state = vi.hoisted(() => ({
  storefront: null as Storefront | null,
  signedIn: false,
  business: { license: "XXX" } as { license: string; ministryNotice?: { badge: { src: string; width: number; height: number }; url: string } },
}));

vi.mock("@/config/business", () => ({
  get BUSINESS() {
    return state.business;
  },
}));

vi.mock("@/lib/bff", () => ({ currentStorefront: async () => state.storefront }));

// Khung không đọc phiên/cookie ở server (ISR): trình duyệt hỏi /api/session và đọc cookie tiền tệ.
beforeEach(() => {
  document.cookie = "minibox_currency=USD";
  vi.stubGlobal("fetch", async (url: string) =>
    url === "/api/session" ? Response.json({ status: state.signedIn ? "signed_in" : "anonymous", linkProvider: null }) : new Response(null, { status: 404 }),
  );
});

vi.mock("@/lib/i18n", async () => {
  const { translator } = await import("@minibox/api-clients");
  const { STORE_TEXT } = await import("@/lib/store-copy");
  return {
    getTranslator: async (locale: string) =>
      translator({ ...STORE_TEXT, ...(locale === "en" ? { "home.title": "Welcome", "home.languages": "Languages", "route.category": "categories" } : {}) }),
    locales: async () => [{ code: "vi", name: "Tiếng Việt" }, { code: "en", name: "English" }],
  };
});

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }), usePathname: () => "/" }));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  document.cookie = "minibox_currency=; Max-Age=0";
  state.storefront = null;
  state.signedIn = false;
  state.business = { license: "XXX" };
});

const taxon = (id: string, name: string) => ({ id, locale: "vi", name, description: null, slug: id });

const storefront: Storefront = {
  categories: [{ ...taxon("do-choi", "Đồ chơi"), children: [{ ...taxon("khung-long", "Khủng long"), children: [] }] }, { ...taxon("trang-tri", "Trang trí"), children: [] }],
  collections: [taxon("mua-dong", "Quà mùa đông")],
};

test("ac174_1 ac250_1 trang chủ: hộp danh mục và bộ sưu tập công khai, một nút chính", async () => {
  state.storefront = storefront;
  render(await Home({ locale: "vi" }));
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(STORE_TEXT["home.title"]);
  const categories = screen.getByRole("region", { name: "Danh mục" });
  expect(within(categories).getAllByRole("heading", { level: 3 }).map((h) => h.textContent)).toEqual(["Đồ chơi", "Trang trí"]);
  expect(within(categories).getByText("1 nhóm nhỏ")).toBeTruthy();
  expect(within(screen.getByRole("region", { name: "Bộ sưu tập" })).getByRole("heading", { name: "Quà mùa đông" }).closest("a")?.getAttribute("href")).toBe(
    "/bo-suu-tap/mua-dong",
  );
  expect(within(categories).getByRole("heading", { name: "Đồ chơi" }).closest("a")?.getAttribute("href")).toBe("/danh-muc/do-choi");
  expect(screen.getByRole("link", { name: "Xem danh mục" }).getAttribute("href")).toBe("/#danh-muc");
  expect(screen.getByRole("img", { name: STORE_TEXT["home.hero.image"] })).toBeTruthy();
});

test("ac250_3 khung: header từ tablet 3 mục có Blog (logo thay Trang chủ, avatar thay Tài khoản), điều hướng dưới 5 mục theo locale, footer có danh mục và ngôn ngữ", async () => {
  state.storefront = storefront;
  state.signedIn = true;
  render(await Home({ locale: "en" }));
  const [header, bottom] = screen.getAllByRole("navigation", { name: "Điều hướng chính" });
  expect(within(header!).getAllByRole("link").map((l) => l.getAttribute("href"))).toEqual(["/en#danh-muc", "/en#bo-suu-tap", "/en/blog"]);
  await waitFor(() =>
    expect(within(bottom!).getAllByRole("link").map((l) => l.getAttribute("href"))).toEqual(["/en", "/en#danh-muc", "/en#bo-suu-tap", "/en/blog", "/en/tai-khoan"]),
  );
  expect(screen.getByRole("link", { name: "Minibox, về trang chủ" }).getAttribute("href")).toBe("/en");
  expect(within(bottom!).getByRole("link", { name: "Trang chủ" }).getAttribute("aria-current")).toBe("page");
  expect(screen.getByRole("link", { name: "Giỏ hàng, 0 sản phẩm" }).getAttribute("href")).toBe("/en/gio-hang");
  const footer = screen.getByRole("contentinfo");
  expect(within(footer).getByRole("link", { name: "Đồ chơi" }).getAttribute("href")).toBe("/en/categories/do-choi");
  expect(within(footer).getByRole("link", { name: "Điều khoản" }).getAttribute("href")).toBe("/en/dieu-khoan");
  const partners = (heading: string) =>
    within(within(footer).getByRole("heading", { name: heading }).nextElementSibling as HTMLElement)
      .getAllByRole("listitem")
      .map((item) => item.getAttribute("title"));
  expect(partners("Thanh toán")).toEqual(["Chuyển khoản VietQR", "Thanh toán khi nhận hàng (COD)"]);
  expect(partners("Vận chuyển")).toEqual(["Giao Hàng Nhanh", "Giao Hàng Tiết Kiệm"]);
  expect(within(footer).getByText("Đã thông báo Bộ Công Thương")).toBeTruthy();
  expect(within(footer).getByText("Giấy phép kinh doanh số XXX")).toBeTruthy();
  const languages = within(footer).getByRole("navigation", { name: "Languages" });
  expect(within(languages).getByRole("link", { name: "Tiếng Việt" }).getAttribute("href")).toBe("/");
  expect(within(languages).getByRole("link", { name: "English" }).getAttribute("aria-current")).toBe("page");
});

test("ac250_3 header: ô tìm gửi tới trang tìm theo locale, nút giao diện, menu ngôn ngữ và tiền tệ theo cookie, avatar tài khoản", async () => {
  state.storefront = storefront;
  state.signedIn = true;
  render(await Home({ locale: "en" }));
  const search = screen.getByRole("search");
  expect(search.getAttribute("action")).toBe("/en/tim-kiem");
  expect(within(search).getByRole("searchbox", { name: "Tìm sản phẩm" }).getAttribute("name")).toBe("q");
  expect(screen.getByRole("button", { name: "Tìm sản phẩm" })).toBeTruthy();
  expect(screen.getByRole("button", { name: /^Giao diện: Theo hệ thống/ })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Ngôn ngữ và tiền tệ: English, USD" })).toBeTruthy();
  expect(await screen.findByRole("button", { name: "Tài khoản, đã đăng nhập" })).toBeTruthy();
});

test("ac250_3 khách chưa đăng nhập: mục Tài khoản dẫn tới đăng nhập", async () => {
  state.storefront = storefront;
  render(await Home({ locale: "vi" }));
  const [, bottom] = screen.getAllByRole("navigation", { name: "Điều hướng chính" });
  expect(within(bottom!).getByRole("link", { name: "Tài khoản" }).getAttribute("href")).toBe("/login");
  expect(screen.getByRole("button", { name: "Tài khoản" })).toBeTruthy();
});

test("trang chủ khi catalog trống: trạng thái trống có một việc tiếp theo, không có nút xem danh mục", async () => {
  state.storefront = { categories: [], collections: [] };
  render(await Home({ locale: "vi" }));
  expect(screen.getByRole("heading", { name: STORE_TEXT["home.empty.title"] })).toBeTruthy();
  expect(screen.getByRole("link", { name: "Tạo tài khoản" }).getAttribute("href")).toBe("/register");
  expect(screen.queryByRole("link", { name: "Xem danh mục" })).toBeNull();
});

test("trang chủ khi catalog lỗi: báo lỗi kèm tải lại, khung vẫn dùng được", async () => {
  render(await Home({ locale: "vi" }));
  expect(screen.getByRole("alert").textContent).toContain(STORE_TEXT["home.error.title"]);
  expect(screen.getByRole("link", { name: "Tải lại trang" }).getAttribute("href")).toBe("/");
  expect(screen.getByRole("navigation", { name: "Ngôn ngữ" })).toBeTruthy();
});

test("footer: có hồ sơ Bộ Công Thương thì hiện biểu tượng được cấp, link tới hồ sơ; hiện số giấy phép", async () => {
  state.storefront = storefront;
  state.business = { license: "41A8012345", ministryNotice: { badge: { src: "/brand/bct.png", width: 300, height: 114 }, url: "https://online.gov.vn/Home/WebDetails/1" } };
  render(await Home({ locale: "vi" }));
  const footer = screen.getByRole("contentinfo");
  const badge = within(footer).getByRole("img", { name: "Đã thông báo Bộ Công Thương" });
  expect(badge.closest("a")?.getAttribute("href")).toBe("https://online.gov.vn/Home/WebDetails/1");
  expect(within(footer).getByText("Giấy phép kinh doanh số 41A8012345")).toBeTruthy();
});
