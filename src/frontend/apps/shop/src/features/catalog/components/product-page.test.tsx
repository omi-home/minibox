import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { ProductPage as ProductPageData, Storefront } from "@/lib/bff";
import { isProductSection, ProductPage, productMetadata } from "./product-page";

const state = vi.hoisted(() => ({
  page: null as ProductPageData | "missing" | null,
  storefront: null as Storefront | null,
  redirects: {} as Record<string, string>,
  fetched: [] as string[],
}));

vi.mock("@/lib/bff", () => ({
  currentStorefront: async () => state.storefront,
  productPage: async () => state.page,
  slugRedirect: async (kind: string, slug: string) => state.redirects[`${kind}/${slug}`] ?? null,
}));

vi.mock("@/lib/i18n", async () => {
  const { translator } = await import("@minibox/api-clients");
  const { STORE_TEXT } = await import("@/lib/store-copy");
  return {
    getTranslator: async (locale: string) =>
      translator({ ...STORE_TEXT, ...(locale === "en" ? { "route.category": "categories", "route.product": "products" } : {}) }),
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

const variant = (id: string, power: string, price: number | null, labels: string[], hasFile = false) => ({ id, sku: id.toUpperCase(), options: { power }, price, hasFile, labels });
const rendition = (path: string) => [{ width: 960, format: "webp", path }];

beforeEach(() => {
  state.storefront = {
    categories: [{ id: "toys", locale: "vi", name: "Đồ chơi", description: null, slug: "do-choi", children: [{ id: "lamps", locale: "vi", name: "Đèn", description: null, slug: "den", children: [] }] }],
    collections: [],
  };
  state.page = {
    id: "p",
    locale: "vi",
    name: "Đèn ngủ gốm",
    description: "<b>Ấm</b> áp",
    slug: "den-ngu",
    categoryId: "lamps",
    taxonIds: [],
    options: [{ code: "power", label: "Nguồn điện", values: [{ code: "usb", label: "USB" }, { code: "battery", label: "Pin" }, { code: "solar", label: "Mặt trời" }] }],
    specs: [
      { label: "Chất liệu", dataType: "multi_select", unit: null, values: ["Gốm", "Gỗ sồi"] },
      { label: "Công suất", dataType: "number", unit: "W", values: ["5.5"] },
      { label: "Chống nước", dataType: "boolean", unit: null, values: ["false"] },
    ],
    variants: [variant("usb", "usb", 150000, ["in_stock"], true), variant("battery", "battery", 180000, ["made_to_order"]), variant("solar", "solar", 99000, ["out_of_stock"])],
    images: [
      { variantId: null, alt: "Đèn trên bàn", width: 960, height: 1200, renditions: rendition("/media/a.webp") },
      { variantId: "battery", alt: "Bản pin", width: 960, height: 1200, renditions: rendition("/media/b.webp") },
    ],
    safety: { warning: "Không để trẻ dưới 3 tuổi tự dùng.", usage: null, claims: [{ kind: "ce", statement: "Đạt chứng nhận CE" }] },
    alternates: [{ locale: "vi", slug: "den-ngu" }],
  };
  document.cookie = "minibox_currency=VND; Path=/";
  vi.stubGlobal("fetch", async (url: string) => {
    state.fetched.push(url);
    if (url === "/api/session") return Response.json({ status: "anonymous", linkProvider: null });
    if (url === "/api/currencies") return Response.json([{ code: "USD", name: "Dollar", symbol: "$", minorUnit: 2, vndPerUnit: 25000 }]);
    return new Response(null, { status: 404 });
  });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  state.fetched = [];
  state.redirects = {};
});

test("ac250_2 trang sản phẩm: đường dẫn danh mục, giá VND, nhãn có sẵn/có file, cảnh báo an toàn, ảnh, mô tả hiện dạng text, thông số", async () => {
  render(await ProductPage({ locale: "vi", section: "san-pham", slug: "den-ngu" }));
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Đèn ngủ gốm");
  expect(within(screen.getByRole("navigation", { name: "Đường dẫn" })).getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual(
    expect.arrayContaining(["/", "/danh-muc/do-choi", "/danh-muc/den"]),
  );
  const header = screen.getByRole("heading", { level: 1 }).parentElement!;
  expect(header.textContent).toContain("150.000");
  expect(within(header).getByText("Có sẵn")).toBeTruthy();
  expect(within(header).getByText("Có file in 3D")).toBeTruthy();
  const safety = screen.getByRole("alert");
  expect(safety.textContent).toContain("Lưu ý an toàn");
  expect(safety.textContent).toContain("Không để trẻ dưới 3 tuổi tự dùng.");
  expect(safety.textContent).toContain("Đạt chứng nhận CE");
  expect(screen.getByRole("img", { name: "Đèn trên bàn" }).getAttribute("src")).toBe("/media/a.webp");
  expect(screen.queryByRole("img", { name: "Bản pin" })).toBeNull(); // ảnh của biến thể khác
  expect(screen.getByText("<b>Ấm</b> áp")).toBeTruthy();
  const specs = screen.getByRole("region", { name: "Thông số" });
  const rows = within(specs).getAllByRole("term").map((term) => `${term.textContent}: ${term.nextElementSibling?.textContent}`);
  expect(rows).toEqual(["Mã: USB", "Chất liệu: Gốm, Gỗ sồi", "Công suất: 5,5 W", "Chống nước: Không"]);
});

test("ac250_2 chọn biến thể: hết hàng không chọn được; đổi biến thể đổi giá, nhãn, ảnh; mobile mở sheet chọn biến thể từ nút mua", async () => {
  render(await ProductPage({ locale: "vi", section: "san-pham", slug: "den-ngu" }));
  const picker = screen.getAllByRole("radiogroup", { name: "Nguồn điện" })[0]!;
  expect(within(picker).getByRole("radio", { name: /Mặt trời/ }).hasAttribute("disabled")).toBe(true);
  expect(within(picker).getByRole("radio", { name: /USB/ }).getAttribute("aria-checked")).toBe("true");
  fireEvent.click(within(picker).getByRole("radio", { name: /Pin/ }));
  const header = screen.getByRole("heading", { level: 1 }).parentElement!;
  await waitFor(() => expect(header.textContent).toContain("180.000"));
  expect(within(header).getByText("In theo đơn")).toBeTruthy();
  expect(within(header).queryByText("Có file in 3D")).toBeNull();
  expect(screen.getByRole("img", { name: "Bản pin" })).toBeTruthy();
  expect(screen.getByText("Đang chọn: Pin")).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: "Đổi biến thể" }));
  const sheet = await screen.findByRole("dialog", { name: "Chọn biến thể" });
  expect(within(sheet).getByRole("radiogroup", { name: "Nguồn điện" })).toBeTruthy();
});

test("ac250_2 chọn tiền tệ khác VND: hiện số quy đổi ghi rõ là ước tính, vẫn thanh toán VND", async () => {
  document.cookie = "minibox_currency=USD; Path=/";
  render(await ProductPage({ locale: "vi", section: "san-pham", slug: "den-ngu" }));
  await waitFor(() => expect(screen.getAllByText(/≈ 6,00\sUS\$/).length).toBeGreaterThan(0));
  expect(screen.getAllByText(/Quy đổi ước tính, thanh toán bằng VND/).length).toBeGreaterThan(0);
  expect(state.fetched.filter((url) => url === "/api/currencies")).toHaveLength(1);
});

test("không có biến thể mua được: nút mua khoá, giá hiện chưa có", async () => {
  state.page = { ...(state.page as ProductPageData), options: [], variants: [variant("x", "usb", null, ["in_stock"])] };
  render(await ProductPage({ locale: "vi", section: "san-pham", slug: "den-ngu" }));
  expect(screen.getAllByRole("button", { name: "Tạm hết biến thể để mua" }).every((button) => button.hasAttribute("disabled"))).toBe(true);
  expect(screen.getAllByText("Chưa có giá").length).toBeGreaterThan(0);
});

test("ac250_2 slug cũ hoặc slug khác bản đang hiện chuyển hướng vĩnh viễn; không có thì 404; tiền tố route.product theo locale", async () => {
  expect(await isProductSection("vi", "san-pham")).toBe(true);
  expect(await isProductSection("en", "products")).toBe(true);
  expect(await isProductSection("vi", "danh-muc")).toBe(false);
  await expect(ProductPage({ locale: "vi", section: "san-pham", slug: "den-ngu-cu" })).rejects.toThrow("NEXT_REDIRECT 308 /san-pham/den-ngu");
  state.page = "missing";
  state.redirects["product/den-cu"] = "den-ngu";
  await expect(ProductPage({ locale: "vi", section: "san-pham", slug: "den-cu" })).rejects.toThrow("NEXT_REDIRECT 308 /san-pham/den-ngu");
  await expect(ProductPage({ locale: "vi", section: "san-pham", slug: "khong-co" })).rejects.toThrow("NEXT_NOT_FOUND");
});

test("ac250_1 trang sản phẩm: hreflang hai chiều theo mọi bản dịch + x-default; JSON-LD Product (VND) và BreadcrumbList thoát </script>", async () => {
  const page = state.page as ProductPageData;
  state.page = { ...page, name: "Đèn </script><script>alert(1)</script>", alternates: [{ locale: "en", slug: "night-lamp" }, { locale: "vi", slug: "den-ngu" }] };
  const languages = { vi: "http://localhost:3000/san-pham/den-ngu", en: "http://localhost:3000/en/products/night-lamp", "x-default": "http://localhost:3000/san-pham/den-ngu" };
  expect((await productMetadata({ locale: "vi", section: "san-pham", slug: "den-ngu" })).alternates?.languages).toEqual(languages);
  state.page = { ...(state.page as ProductPageData), locale: "en", slug: "night-lamp" };
  const en = await productMetadata({ locale: "en", section: "products", slug: "night-lamp" });
  expect(en.alternates).toEqual({ canonical: "http://localhost:3000/en/products/night-lamp", languages });
  expect(en.robots).toBeUndefined();

  const { container } = render(await ProductPage({ locale: "en", section: "products", slug: "night-lamp" }));
  const scripts = [...container.querySelectorAll('script[type="application/ld+json"]')];
  expect(scripts.map((script) => script.innerHTML).join("")).not.toContain("</script>");
  const [product, breadcrumb] = scripts.map((script) => JSON.parse(script.textContent!));
  expect(product).toMatchObject({
    "@type": "Product",
    name: "Đèn </script><script>alert(1)</script>",
    url: "http://localhost:3000/en/products/night-lamp",
    image: ["http://localhost:3000/media/a.webp"],
    offers: { "@type": "AggregateOffer", priceCurrency: "VND", lowPrice: 150000, highPrice: 180000, offerCount: 2, availability: "https://schema.org/InStock" },
  });
  expect(breadcrumb["@type"]).toBe("BreadcrumbList");
  expect(breadcrumb.itemListElement.map((item: { item: string }) => item.item)).toEqual([
    "http://localhost:3000/en",
    "http://localhost:3000/en/categories/do-choi",
    "http://localhost:3000/en/categories/den",
    "http://localhost:3000/en/products/night-lamp",
  ]);

  // Chưa có bản en: trang /en hiện bản vi → noindex, hreflang không có en.
  state.page = { ...page, alternates: [{ locale: "vi", slug: "den-ngu" }] };
  const fallback = await productMetadata({ locale: "en", section: "products", slug: "den-ngu" });
  expect(fallback.robots).toEqual({ index: false, follow: true });
  expect(fallback.alternates?.languages).toEqual({ vi: languages.vi, "x-default": languages.vi });
});

test("metadata: tiêu đề theo tên, canonical tự trỏ; bản dịch fallback thì noindex; BFF lỗi thì trang báo lỗi kèm tải lại", async () => {
  const metadata = await productMetadata({ locale: "vi", section: "san-pham", slug: "den-ngu" });
  expect(metadata.title).toBe("Đèn ngủ gốm");
  expect(metadata.alternates?.canonical).toBe("http://localhost:3000/san-pham/den-ngu");
  expect(metadata.robots).toBeUndefined();
  const fallback = await productMetadata({ locale: "en", section: "products", slug: "den-ngu" });
  expect(fallback.robots).toEqual({ index: false, follow: true });
  state.page = null;
  render(await ProductPage({ locale: "vi", section: "san-pham", slug: "den-ngu" }));
  expect(screen.getByRole("alert").textContent).toContain("Chưa tải được sản phẩm");
  expect(screen.getByRole("link", { name: "Tải lại" }).getAttribute("href")).toBe("/san-pham/den-ngu");
});
