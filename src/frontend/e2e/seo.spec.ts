import { expect, test } from "@playwright/test";
import { APPS, LOCALIZATION_STUB } from "../playwright.config";

// #397 (CR #387, spec §6.6): SEO đa ngôn ngữ ở shop qua BFF thật + stub localization (vi, en).
test.beforeAll(async ({ request }) => {
  await request.post(`${LOCALIZATION_STUB}/__reset`);
});

// Mặc định không đặt SHOP_PUBLIC_URL nên URL tuyệt đối dùng gốc dev.
const SITE = "http://localhost:3000";

// Đọc HTML do SSR trả (thứ crawler thấy, không chạy JS) rồi phân tích bằng DOMParser của trình duyệt.
const seo = async (page: import("@playwright/test").Page, path: string) => {
  const response = await page.request.get(`${APPS.shop}${path}`);
  const html = await response.text();
  const head = await page.evaluate((source) => {
    const doc = new DOMParser().parseFromString(source, "text/html");
    const attr = (selector: string, name: string) => doc.querySelector(selector)?.getAttribute(name) ?? null;
    return {
      lang: doc.documentElement.getAttribute("lang"),
      canonical: attr('link[rel="canonical"]', "href"),
      robots: doc.querySelectorAll('meta[name="robots"]').length,
      robotsContent: attr('meta[name="robots"]', "content"),
      jsonLd: [...doc.querySelectorAll('script[type="application/ld+json"]')].map((e) => JSON.parse(e.textContent ?? "null")),
      ogLocale: attr('meta[property="og:locale"]', "content"),
      hreflang: Object.fromEntries([...doc.querySelectorAll('link[rel="alternate"][hreflang]')].map((e) => [e.getAttribute("hreflang"), e.getAttribute("href")])),
    };
  }, html);
  return { status: response.status(), ...head };
};

test("html lang, canonical tự trỏ, hreflang hai chiều + x-default", async ({ page }) => {
  const vi = await seo(page, "/");
  const en = await seo(page, "/en");
  const all = { vi: SITE, en: `${SITE}/en`, "x-default": SITE };
  expect(vi).toMatchObject({ status: 200, lang: "vi", canonical: SITE, robots: 0, ogLocale: "vi", hreflang: all });
  expect(en).toMatchObject({ status: 200, lang: "en", canonical: `${SITE}/en`, robots: 0, ogLocale: "en", hreflang: all });
});

test("sitemap theo locale kèm xhtml:link alternate", async ({ request }) => {
  const res = await request.get(`${APPS.shop}/sitemap.xml`);
  expect(res.status()).toBe(200);
  const xml = await res.text();
  expect(xml).toContain('xmlns:xhtml="http://www.w3.org/1999/xhtml"');
  expect(xml.match(/<loc>[^<]+<\/loc>/g)?.slice(0, 2)).toEqual([`<loc>${SITE}</loc>`, `<loc>${SITE}/en</loc>`]);
  expect(xml).toContain(`<xhtml:link rel="alternate" hreflang="en" href="${SITE}/en" />`);
});

// #522 (findings 173.152, 173.155, 235.120): trang catalog qua BFF thật + stub catalog. Chuỗi route.* bản en chưa dịch nên tiền tố
// mục bản en rơi về bản vi (`/en/san-pham/…`). Đèn ngủ gốm có bản vi + en; T-Rex chỉ có bản vi.
const LAMP = { vi: `${SITE}/san-pham/den-ngu-gom`, en: `${SITE}/en/san-pham/ceramic-night-lamp`, "x-default": `${SITE}/san-pham/den-ngu-gom` };

test("ac250_1 sitemap gồm danh mục, bộ sưu tập, sản phẩm published theo từng bản dịch kèm alternate; sản phẩm không công khai không có", async ({ request }) => {
  const xml = await (await request.get(`${APPS.shop}/sitemap.xml`)).text();
  const locs = xml.match(/<loc>[^<]+<\/loc>/g)?.map((loc) => loc.slice(5, -6)) ?? [];
  expect(locs).toEqual(
    expect.arrayContaining([
      `${SITE}/danh-muc/do-choi-khop-noi`,
      `${SITE}/en/danh-muc/khung-long`,
      `${SITE}/bo-suu-tap/qua-mua-dong`,
      `${SITE}/en/bo-suu-tap/qua-mua-dong`,
      LAMP.vi,
      LAMP.en,
      `${SITE}/san-pham/khung-long-t-rex`,
    ]),
  );
  expect(locs).not.toContain(`${SITE}/en/san-pham/khung-long-t-rex`); // chưa có bản en
  expect(locs.some((loc) => loc.includes("rong-khop-noi"))).toBe(false); // không trong danh sách công khai của catalog
  expect(xml).toContain(`<xhtml:link rel="alternate" hreflang="en" href="${LAMP.en}" />`);
  expect(xml).toContain(`<xhtml:link rel="alternate" hreflang="vi" href="${LAMP.vi}" />`);
});

test("ac250_1 trang sản phẩm: canonical tự trỏ, hreflang hai chiều + x-default, og:locale, JSON-LD Product VND + BreadcrumbList", async ({ page }) => {
  const vi = await seo(page, "/san-pham/den-ngu-gom");
  const en = await seo(page, "/en/san-pham/ceramic-night-lamp");
  expect(vi).toMatchObject({ status: 200, lang: "vi", canonical: LAMP.vi, robots: 0, ogLocale: "vi", hreflang: LAMP });
  expect(en).toMatchObject({ status: 200, lang: "en", canonical: LAMP.en, robots: 0, ogLocale: "en", hreflang: LAMP });
  const product = en.jsonLd.find((item) => item["@type"] === "Product");
  expect(product).toMatchObject({ name: "Ceramic night lamp", url: LAMP.en, offers: { priceCurrency: "VND", lowPrice: 90000, highPrice: 120000 } });
  const breadcrumb = vi.jsonLd.find((item) => item["@type"] === "BreadcrumbList");
  expect(breadcrumb.itemListElement.at(-1)).toMatchObject({ name: "Đèn ngủ gốm", item: LAMP.vi });
});

test("ac250_1 trang fallback (chưa có bản en) noindex, hreflang chỉ trỏ bản đã xuất bản; danh mục có hreflang + BreadcrumbList", async ({ page }) => {
  const fallback = await seo(page, "/en/san-pham/khung-long-t-rex");
  const rex = `${SITE}/san-pham/khung-long-t-rex`;
  expect(fallback).toMatchObject({ status: 200, lang: "en", canonical: `${SITE}/en/san-pham/khung-long-t-rex`, hreflang: { vi: rex, "x-default": rex } });
  expect(fallback.robotsContent).toContain("noindex");
  const category = await seo(page, "/danh-muc/khung-long");
  const dinos = { vi: `${SITE}/danh-muc/khung-long`, en: `${SITE}/en/danh-muc/khung-long`, "x-default": `${SITE}/danh-muc/khung-long` };
  expect(category).toMatchObject({ status: 200, canonical: dinos.vi, robots: 0, hreflang: dinos });
  expect(category.jsonLd[0]["@type"]).toBe("BreadcrumbList");
  expect(category.jsonLd[0].itemListElement.map((item: { item: string }) => item.item)).toEqual([SITE, `${SITE}/danh-muc/do-choi-khop-noi`, dinos.vi]);
});

test("ac250_1 slug cũ theo lịch sử chuyển hướng 308 về slug hiện hành (danh mục, sản phẩm)", async ({ request }) => {
  for (const [old, current] of [["/danh-muc/do-choi", "/danh-muc/do-choi-khop-noi"], ["/san-pham/den-ngu", "/san-pham/den-ngu-gom"]]) {
    const response = await request.get(`${APPS.shop}${old}`, { maxRedirects: 0 });
    expect(response.status()).toBe(308);
    expect(response.headers().location?.split(", ")).toContain(current);
  }
});

test("không tự redirect theo Accept-Language/cookie: một URL một ngôn ngữ", async ({ browser }) => {
  const context = await browser.newContext({ locale: "en-US", extraHTTPHeaders: { "accept-language": "en-US,en;q=0.9" } });
  await context.addCookies([{ name: "minibox_locale", value: "en", url: APPS.shop }]);
  const page = await context.newPage();
  const response = await page.goto(`${APPS.shop}/`);
  expect(response?.request().redirectedFrom()).toBeNull();
  await expect(page).toHaveURL(`${APPS.shop}/`);
  await expect(page.locator("html")).toHaveAttribute("lang", "vi");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Chào mừng đến Minibox");
  await context.close();
});

test("URL không khớp route trả 404 có noindex", async ({ page }) => {
  const response = await page.goto(`${APPS.shop}/khong/co/trang`);
  expect(response?.status()).toBe(404);
  await expect(page.locator('head meta[name="robots"]')).toHaveAttribute("content", /noindex/);
});
