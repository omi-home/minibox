import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { SearchQuery, SearchResults, Storefront } from "@/lib/bff";
import { TaxonPage, taxonMetadata } from "./taxon-page";

const state = vi.hoisted(() => ({
  storefront: null as Storefront | null,
  results: null as SearchResults | null,
  queries: [] as SearchQuery[],
  redirects: {} as Record<string, string>,
  fetched: [] as string[],
  slugs: {} as Record<string, { id: string; locale: string; slug: string }[]>,
}));

vi.mock("@/lib/bff", () => ({
  currentStorefront: async () => state.storefront,
  searchProducts: async (query: SearchQuery) => {
    state.queries.push(query);
    return state.results;
  },
  slugRedirect: async (kind: string, slug: string) => state.redirects[`${kind}/${slug}`] ?? null,
  publicSlugs: async (kind: string) => state.slugs[kind] ?? [],
}));

vi.mock("@/lib/i18n", async () => {
  const { translator } = await import("@minibox/api-clients");
  const { STORE_TEXT } = await import("@/lib/store-copy");
  return {
    getTranslator: async (locale: string) =>
      translator({ ...STORE_TEXT, ...(locale === "en" ? { "route.category": "categories", "route.collection": "collections", "route.product": "products" } : {}) }),
    locales: async () => [{ code: "vi", name: "Tiếng Việt" }, { code: "en", name: "English" }],
  };
});

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/",
  notFound: () => {
    throw new Error("NEXT_NOT_FOUND");
  },
  permanentRedirect: (url: string) => {
    throw new Error(`NEXT_REDIRECT 308 ${url}`);
  },
}));

const node = (id: string, name: string, slug: string, children: Storefront["categories"] = [], locale = "vi") => ({ id, locale, name, description: null, slug, children });
const card = (id: string, name: string, price: number | null, variantCount = 1) => ({ id, slug: id, name, price, variantCount });
const facets = (overrides: Partial<SearchResults["facets"]> = {}) => ({ categories: [], inStock: 1, needsPrint: 1, hasFile: 0, ...overrides });

beforeEach(() => {
  state.storefront = {
    categories: [node("toys", "Đồ chơi", "do-choi", [node("dino", "Khủng long", "khung-long")]), node("decor", "Trang trí", "trang-tri")],
    collections: [{ id: "winter", locale: "vi", name: "Quà mùa đông", description: "Ấm áp", slug: "qua-mua-dong" }],
  };
  state.results = { products: [card("lamp", "Đèn ngủ", 150000, 2), card("robot", "Robot", null)], facets: facets() };
  vi.stubGlobal("fetch", async (url: string) => {
    state.fetched.push(url);
    if (url === "/api/session") return Response.json({ status: "anonymous", linkProvider: null });
    return Response.json({ products: [card("robot", "Robot", 90000)], facets: facets({ inStock: 1 }) });
  });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  state.queries = [];
  state.fetched = [];
  state.redirects = {};
  state.slugs = {};
  window.history.replaceState(null, "", "/");
});

test("ac250_1 trang danh mục: đường dẫn, tiêu đề, lối vào danh mục con, sản phẩm của cả cây con kèm giá và link theo locale", async () => {
  render(await TaxonPage({ locale: "vi", section: "danh-muc", slug: "do-choi" }));
  expect(state.queries).toEqual([{ categoryId: "toys" }]);
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Đồ chơi");
  expect(within(screen.getByRole("navigation", { name: "Nhóm nhỏ trong hộp này" })).getByRole("link", { name: "Khủng long" }).getAttribute("href")).toBe(
    "/danh-muc/khung-long",
  );
  const lamp = screen.getByRole("heading", { level: 3, name: "Đèn ngủ" }).closest("a")!;
  expect(lamp.getAttribute("href")).toBe("/san-pham/lamp");
  expect(lamp.textContent).toContain("Từ");
  expect(lamp.textContent).toContain("150.000");
  expect(screen.getByRole("heading", { level: 3, name: "Robot" }).closest("a")!.textContent).toContain("Chưa có giá");
  expect(screen.getByRole("status").textContent).toBe("2 sản phẩm");
});

test("ac250_1 danh mục con: đường dẫn có danh mục cha; bản en dùng tiền tố mục theo locale", async () => {
  render(await TaxonPage({ locale: "en", section: "categories", slug: "khung-long" }));
  expect(state.queries).toEqual([{ locale: "en", categoryId: "dino" }]);
  const trail = screen.getByRole("navigation", { name: "Đường dẫn" });
  expect(within(trail).getAllByRole("link").map((link) => link.getAttribute("href"))).toContain("/en/categories/do-choi");
  expect(screen.getByRole("heading", { level: 3, name: "Đèn ngủ" }).closest("a")!.getAttribute("href")).toBe("/en/products/lamp");
});

test("ac250_1 trang bộ sưu tập lọc theo taxonId, có bộ lọc danh mục trong bộ sưu tập", async () => {
  state.results = { products: [card("lamp", "Đèn ngủ", 1000)], facets: facets({ categories: [{ categoryId: "dino", count: 1 }] }) };
  render(await TaxonPage({ locale: "vi", section: "bo-suu-tap", slug: "qua-mua-dong" }));
  expect(state.queries).toEqual([{ taxonId: "winter" }]);
  expect(screen.getByText("Ấm áp")).toBeTruthy();
  const filters = screen.getByRole("complementary", { name: "Bộ lọc" });
  expect(within(filters).getAllByRole("radio").length).toBe(2); // Tất cả + Khủng long (chỉ danh mục có trong kết quả)
});

test("ac250_1 slug cũ chuyển hướng vĩnh viễn tới slug hiện hành; tiền tố mục lạ hoặc slug không có thì 404", async () => {
  state.redirects["category/do-choi-cu"] = "do-choi";
  await expect(TaxonPage({ locale: "vi", section: "danh-muc", slug: "do-choi-cu" })).rejects.toThrow("NEXT_REDIRECT 308 /danh-muc/do-choi");
  await expect(TaxonPage({ locale: "vi", section: "danh-muc", slug: "khong-co" })).rejects.toThrow("NEXT_NOT_FOUND");
  await expect(TaxonPage({ locale: "vi", section: "categories", slug: "do-choi" })).rejects.toThrow("NEXT_NOT_FOUND");
  await expect(TaxonPage({ locale: "vi", section: "danh-muc", slug: "qua-mua-dong" })).rejects.toThrow("NEXT_NOT_FOUND");
});

test("ac250_1 metadata: tiêu đề theo taxon, canonical tự trỏ; bản dịch fallback thì noindex", async () => {
  const metadata = await taxonMetadata({ locale: "vi", section: "danh-muc", slug: "do-choi" });
  expect(metadata.title).toBe("Đồ chơi");
  expect(metadata.alternates?.canonical).toBe("http://localhost:3000/danh-muc/do-choi");
  expect(metadata.robots).toBeUndefined();
  const fallback = await taxonMetadata({ locale: "en", section: "categories", slug: "do-choi" });
  expect(fallback.robots).toEqual({ index: false, follow: true });
  expect(fallback.alternates?.canonical).toBe("http://localhost:3000/en/categories/do-choi");
  expect(fallback.alternates?.languages).toEqual({}); // chưa có bản dịch nào trong danh sách công khai
});

test("ac250_1 hreflang hai chiều theo bản dịch đã xuất bản + x-default; fallback noindex không tự nhận bản en; JSON-LD BreadcrumbList", async () => {
  state.slugs.category = [
    { id: "toys", locale: "en", slug: "toys" },
    { id: "toys", locale: "vi", slug: "do-choi" },
    { id: "toys", locale: "ja", slug: "omocha" }, // locale đã tắt: bỏ
  ];
  const languages = { vi: "http://localhost:3000/danh-muc/do-choi", en: "http://localhost:3000/en/categories/toys", "x-default": "http://localhost:3000/danh-muc/do-choi" };
  const vi = await taxonMetadata({ locale: "vi", section: "danh-muc", slug: "do-choi" });
  expect(vi.alternates?.languages).toEqual(languages);
  expect(vi.openGraph).toMatchObject({ locale: "vi", alternateLocale: ["en"] });
  state.storefront!.categories[0] = { ...state.storefront!.categories[0], locale: "en", name: "Toys", slug: "toys" };
  const en = await taxonMetadata({ locale: "en", section: "categories", slug: "toys" });
  expect(en.alternates).toEqual({ canonical: "http://localhost:3000/en/categories/toys", languages });
  expect(en.robots).toBeUndefined();

  const { container } = render(await TaxonPage({ locale: "en", section: "categories", slug: "toys" }));
  const breadcrumb = JSON.parse(container.querySelector('script[type="application/ld+json"]')!.textContent!);
  expect(breadcrumb).toMatchObject({ "@type": "BreadcrumbList" });
  expect(breadcrumb.itemListElement.at(-1)).toEqual({ "@type": "ListItem", position: 2, name: "Toys", item: "http://localhost:3000/en/categories/toys" });

  // Bản en chưa có: trang /en hiện bản vi (fallback) → noindex, hreflang chỉ trỏ bản vi.
  state.slugs.category = [{ id: "toys", locale: "vi", slug: "do-choi" }];
  state.storefront!.categories[0] = { ...state.storefront!.categories[0], locale: "vi", name: "Đồ chơi", slug: "do-choi" };
  const fallback = await taxonMetadata({ locale: "en", section: "categories", slug: "do-choi" });
  expect(fallback.robots).toEqual({ index: false, follow: true });
  expect(fallback.alternates?.languages).toEqual({ vi: languages.vi, "x-default": languages.vi });
});

test("ac250_1 đổi bộ lọc: gọi /api/search với điều kiện của trang + bộ lọc, ghi bộ lọc vào URL, lưới đổi theo; bộ lọc trong URL áp dụng khi mở trang", async () => {
  render(await TaxonPage({ locale: "vi", section: "danh-muc", slug: "do-choi" }));
  const filters = screen.getByRole("complementary", { name: "Bộ lọc" });
  expect(within(filters).getByRole("checkbox", { name: "Kèm file in 3D" }).hasAttribute("disabled")).toBe(true); // facet = 0
  fireEvent.click(within(filters).getByRole("checkbox", { name: "Có sẵn để giao" }));
  await waitFor(() => expect(screen.queryByRole("heading", { level: 3, name: "Đèn ngủ" })).toBeNull());
  expect(state.fetched).toContain("/api/search?inStock=true&categoryId=toys");
  expect(window.location.search).toBe("?inStock=true");
  expect(screen.getByRole("heading", { level: 3, name: "Robot" }).closest("a")!.textContent).toContain("90.000");

  cleanup();
  state.fetched = [];
  window.history.replaceState(null, "", "/danh-muc/do-choi?sort=price_asc&minPrice=5000");
  render(await TaxonPage({ locale: "vi", section: "danh-muc", slug: "do-choi" }));
  await waitFor(() => expect(state.fetched).toContain("/api/search?sort=price_asc&minPrice=5000&categoryId=toys"));
});

test("đổi bộ lọc mà BFF lỗi: báo lỗi kèm thử lại; khoảng giá ngược báo lỗi, không gọi API", async () => {
  render(await TaxonPage({ locale: "vi", section: "danh-muc", slug: "do-choi" }));
  vi.stubGlobal("fetch", async (url: string) => {
    state.fetched.push(url);
    return new Response(null, { status: 503 });
  });
  const filters = screen.getByRole("complementary", { name: "Bộ lọc" });
  fireEvent.click(within(filters).getByRole("checkbox", { name: "In theo đơn" }));
  expect((await screen.findByRole("alert")).textContent).toContain("Chưa tải được sản phẩm");
  expect(screen.getByRole("button", { name: "Thử lại" })).toBeTruthy();

  state.fetched = [];
  fireEvent.change(within(filters).getByRole("textbox", { name: "Từ" }), { target: { value: "9000" } });
  fireEvent.change(within(filters).getByRole("textbox", { name: "Đến" }), { target: { value: "100" } });
  fireEvent.submit(within(filters).getByRole("textbox", { name: "Đến" }).closest("form")!);
  expect(within(filters).getByText("Giá “từ” phải nhỏ hơn giá “đến”.")).toBeTruthy();
  expect(state.fetched).toEqual([]);
});

test("catalog/BFF lỗi khi dựng trang: báo lỗi kèm tải lại, khung vẫn dùng được", async () => {
  state.storefront = null;
  render(await TaxonPage({ locale: "vi", section: "danh-muc", slug: "do-choi" }));
  expect(screen.getByRole("alert").textContent).toContain("Chưa tải được danh mục");
  state.storefront = { categories: [node("toys", "Đồ chơi", "do-choi")], collections: [] };
  state.results = null;
  cleanup();
  render(await TaxonPage({ locale: "vi", section: "danh-muc", slug: "do-choi" }));
  expect(screen.getByRole("alert").textContent).toContain("Chưa tải được sản phẩm");
});
