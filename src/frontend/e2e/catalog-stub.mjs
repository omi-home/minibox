// Stub route công khai của service catalog cho e2e (contracts/openapi/catalog.yaml: GET /categories, /collections, /search,
// /search/facets, /slug-redirects/{kind}/{slug}, /slugs/{kind}, /products/{slug}, /products/{id}/safety, /variants/{id}/supply) và GET /media của
// content mà bff-shop gọi để dựng điều hướng, trang chủ, trang danh mục/bộ sưu tập và trang sản phẩm. Dữ liệu
// cố định, tên theo locale yêu cầu (thiếu bản dịch thì trả bản vi như catalog). Tìm kiếm lọc như catalog: danh mục gồm danh mục con,
// bộ sưu tập theo taxonId, giá, cờ cung cấp, sắp xếp theo giá.
import http from "node:http";

const port = Number(process.argv[2] ?? 3106);
const names = {
  vi: { toys: "Đồ chơi khớp nối", dino: "Khủng long", decor: "Trang trí bàn làm việc", winter: "Quà mùa đông", rex: "Khủng long T-Rex", dragon: "Rồng khớp nối", lamp: "Đèn ngủ gốm" },
  en: { toys: "Articulated toys", dino: "Dinosaurs", decor: "Desk decor", winter: "Winter gifts", rex: "T-Rex dinosaur", dragon: "Articulated dragon", lamp: "Ceramic night lamp" },
};
const id = (n) => `019a0000-0000-7000-8000-${String(n).padStart(12, "0")}`;
const toys = id(1);
const dino = id(2);
const decor = id(3);
const winter = id(4);
// Biến thể đang bán: sản phẩm, danh mục, bộ sưu tập, giá, cờ cung cấp.
const variants = [
  { variant: id(21), product: id(11), key: "rex", slug: "khung-long-t-rex", category: dino, taxa: [winter], price: 120000, inStock: true, needsPrint: false, hasFile: true },
  { variant: id(22), product: id(11), key: "rex", slug: "khung-long-t-rex", category: dino, taxa: [winter], price: 180000, inStock: false, needsPrint: true, hasFile: true },
  { variant: id(23), product: id(12), key: "dragon", slug: "rong-khop-noi", category: toys, taxa: [], price: 250000, inStock: false, needsPrint: true, hasFile: false },
  { variant: id(24), product: id(13), key: "lamp", slug: "den-ngu-gom", category: decor, taxa: [winter], price: 90000, inStock: true, needsPrint: false, hasFile: false },
];
// Trang sản phẩm "Đèn ngủ gốm": nguồn điện USB (có sẵn, có file), pin (in theo đơn), năng lượng mặt trời (chưa có giá: không chọn được).
const lampVariants = [
  { id: id(24), sku: "LAMP-USB", options: [{ code: "power-source", value: "usb" }], price: 90000, hasFile: true, label: "in_stock" },
  { id: id(25), sku: "LAMP-BAT", options: [{ code: "power-source", value: "battery" }], price: 120000, hasFile: false, label: "made_to_order" },
  { id: id(26), sku: "LAMP-SUN", options: [{ code: "power-source", value: "solar" }], price: null, hasFile: false, label: "made_to_order" },
];
const lampText = {
  vi: { power: "Nguồn điện", usb: "Cổng USB", battery: "Pin sạc", solar: "Năng lượng mặt trời", description: "Đèn ngủ in gốm, ánh sáng vàng ấm.\nCao 18 cm." },
  en: { power: "Power source", usb: "USB port", battery: "Rechargeable battery", solar: "Solar", description: "Ceramic printed night lamp with warm light." },
};
// Trang sản phẩm hai thuộc tính "Khủng long T-Rex": cỡ S/M/L × màu xanh/tím/vàng; L chỉ có L-vàng chưa giá, vàng chỉ có thêm S-vàng
// hết hàng → L và vàng bị khoá.
const rexVariants = [
  ["S", "green", 120000, "in_stock"],
  ["M", "green", 150000, "in_stock"],
  ["M", "purple", 160000, "made_to_order"],
  ["L", "yellow", null, "made_to_order"],
  ["S", "yellow", 110000, "out_of_stock"],
].map(([size, color, price, label], index) => ({
  id: id(31 + index), sku: `REX-${size}-${color}`.toUpperCase(), price, hasFile: true, label,
  options: [{ code: "size", value: size }, { code: "color", value: color }],
}));
// Slug công khai theo locale (sitemap, hreflang): danh mục/bộ sưu tập có cả bản en (stub trả cùng slug), đèn ngủ có bản en,
// T-Rex chỉ có bản vi (trang /en hiện fallback).
const both = (n, slug) => ["vi", "en"].map((locale) => ({ id: id(n), locale, slug }));
const publicSlugs = {
  category: [...both(1, "do-choi-khop-noi"), ...both(2, "khung-long"), ...both(3, "trang-tri-ban")],
  collection: both(4, "qua-mua-dong"),
  product: [{ id: id(11), locale: "vi", slug: "khung-long-t-rex" }, { id: id(13), locale: "en", slug: "ceramic-night-lamp" }, { id: id(13), locale: "vi", slug: "den-ngu-gom" }],
};
const subtree = { [toys]: [toys, dino], [dino]: [dino], [decor]: [decor] };

const search = (params) => {
  const flag = (name) => params.get(name) === "true";
  const number = (name) => (params.has(name) ? Number(params.get(name)) : undefined);
  const categoryId = params.get("categoryId");
  const taxonId = params.get("taxonId");
  const minPrice = number("minPrice");
  const maxPrice = number("maxPrice");
  const matched = variants.filter(
    (v) =>
      (!categoryId || (subtree[categoryId] ?? []).includes(v.category)) &&
      (!taxonId || v.taxa.includes(taxonId)) &&
      (minPrice === undefined || v.price >= minPrice) &&
      (maxPrice === undefined || v.price <= maxPrice) &&
      (!flag("inStock") || v.inStock) &&
      (!flag("needsPrint") || v.needsPrint) &&
      (!flag("hasFile") || v.hasFile),
  );
  const sort = params.get("sort");
  if (sort === "price_asc") matched.sort((a, b) => a.price - b.price);
  if (sort === "price_desc") matched.sort((a, b) => b.price - a.price);
  return matched;
};

http
  .createServer((req, res) => {
    const url = new URL(req.url ?? "/", "http://stub");
    const locale = url.searchParams.get("locale") in names ? url.searchParams.get("locale") : "vi";
    const text = names[locale];
    const node = (n, key, slug, children = []) => ({ id: id(n), locale, name: text[key], description: null, slug, children });
    const redirect = url.pathname.match(/^\/slug-redirects\/(\w+)\/(.+)$/);
    let body;
    if (url.pathname === "/categories") body = [node(1, "toys", "do-choi-khop-noi", [node(2, "dino", "khung-long")]), node(3, "decor", "trang-tri-ban")];
    else if (url.pathname === "/collections") body = [{ id: winter, locale, name: text.winter, description: "Đồ in tặng dịp cuối năm.", slug: "qua-mua-dong" }];
    else if ((url.pathname === "/search" || url.pathname === "/search/facets") && !url.searchParams.get("categoryId") && !url.searchParams.get("taxonId") && !url.searchParams.get("q")) {
      res.writeHead(400, { "content-type": "application/problem+json" });
      res.end(JSON.stringify({ status: 400, title: "validation_failed", type: "about:blank", code: "validation_failed" }));
      return;
    } else if (url.pathname === "/search")
      body = search(url.searchParams).map((v) => ({ variantId: v.variant, productId: v.product, sku: v.variant.slice(-4), name: text[v.key], slug: v.slug, match: "text", score: 0, price: v.price }));
    else if (url.pathname === "/search/facets") {
      const matched = search(url.searchParams);
      const categories = [...new Set(matched.map((v) => v.category))].map((categoryId) => ({ categoryId, count: matched.filter((v) => v.category === categoryId).length }));
      const count = (name) => matched.filter((v) => v[name]).length;
      body = { categories, attributes: [], flags: { inStock: count("inStock"), needsPrint: count("needsPrint"), hasFile: count("hasFile") } };
    } else if (redirect && redirect[1] === "category" && redirect[2] === "do-choi") body = { locale, slug: "do-choi-khop-noi" };
    else if (redirect && redirect[1] === "product" && redirect[2] === "den-ngu") body = { locale, slug: "den-ngu-gom" };
    else if (url.pathname === "/products/khung-long-t-rex")
      body = {
        id: id(11), locale: "vi", name: names.vi.rex, description: null, slug: "khung-long-t-rex", seoTitle: null, seoDescription: null,
        categoryId: dino, taxonIds: [winter], attributes: [],
        specs: [{ code: "jointed", label: "Khớp cử động", dataType: "boolean", unit: null, values: ["true"] }],
        options: [
          { code: "size", label: "Cỡ", values: ["S", "M", "L"].map((code) => ({ code, label: code })) },
          { code: "color", label: "Màu", values: [["green", "Xanh lá"], ["purple", "Tím"], ["yellow", "Vàng"]].map(([code, label]) => ({ code, label })) },
        ],
        variants: rexVariants.map(({ label, ...variant }) => variant),
        media: [],
        alternates: [{ locale: "vi", slug: "khung-long-t-rex" }],
      };
    else if (url.pathname === `/products/${id(11)}/safety`) body = { warning: null, usage: null, claims: [] };
    else if (url.pathname === "/products/den-ngu-gom" || url.pathname === "/products/ceramic-night-lamp") {
      const own = locale === "en" && url.pathname.endsWith("ceramic-night-lamp") ? "en" : "vi";
      const words = lampText[own];
      body = {
        id: id(13), locale: own, name: names[own].lamp, description: words.description, slug: own === "en" ? "ceramic-night-lamp" : "den-ngu-gom",
        seoTitle: null, seoDescription: null, categoryId: decor, taxonIds: [winter], attributes: [],
        specs: [
          { code: "material", label: own === "en" ? "Material" : "Chất liệu", dataType: "select", unit: null, values: [own === "en" ? "Ceramic" : "Gốm"] },
          { code: "height", label: own === "en" ? "Height" : "Chiều cao", dataType: "number", unit: "cm", values: ["18"] },
        ],
        options: [{ code: "power-source", label: words.power, values: ["usb", "battery", "solar"].map((code) => ({ code, label: words[code] })) }],
        variants: lampVariants.map(({ label, ...variant }) => variant),
        media: [],
        alternates: [{ locale: "vi", slug: "den-ngu-gom" }, { locale: "en", slug: "ceramic-night-lamp" }],
      };
    } else if (url.pathname === `/products/${id(13)}/safety`)
      body = { warning: "Không để trẻ dưới 3 tuổi chơi một mình.", usage: "Rút điện khi không dùng.", claims: [{ kind: "material", statement: "Men gốm không chì" }] };
    else if (url.pathname.startsWith("/variants/") && url.pathname.endsWith("/supply")) {
      const variant = [...lampVariants, ...rexVariants].find((item) => item.id === url.pathname.split("/")[2]);
      if (variant) body = { supplyMethod: "stock_then_make", available: 1, fromStock: 1, toMake: 0, unavailable: 0, labels: [variant.label] };
    } else if (url.pathname === "/media") body = [];
    else if (url.pathname.startsWith("/slugs/")) body = publicSlugs[url.pathname.slice("/slugs/".length)];
    res.writeHead(body ? 200 : 404, { "content-type": "application/json" });
    res.end(JSON.stringify(body ?? { status: 404, title: "not_found", type: "about:blank" }));
  })
  .listen(port, "127.0.0.1");
