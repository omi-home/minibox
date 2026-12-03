// Stub route công khai của service catalog cho e2e (contracts/openapi/catalog.yaml: GET /categories, GET /collections) mà bff-shop
// gọi để dựng điều hướng và trang chủ shop. Dữ liệu cố định, tên theo locale yêu cầu (thiếu bản dịch thì trả bản vi như catalog).
import http from "node:http";

const port = Number(process.argv[2] ?? 3106);
const names = {
  vi: { toys: "Đồ chơi khớp nối", dino: "Khủng long", decor: "Trang trí bàn làm việc", winter: "Quà mùa đông" },
  en: { toys: "Articulated toys", dino: "Dinosaurs", decor: "Desk decor", winter: "Winter gifts" },
};
const id = (n) => `019a0000-0000-7000-8000-${String(n).padStart(12, "0")}`;

http
  .createServer((req, res) => {
    const url = new URL(req.url ?? "/", "http://stub");
    const locale = url.searchParams.get("locale") in names ? url.searchParams.get("locale") : "vi";
    const text = names[locale];
    const node = (n, key, slug, children = []) => ({ id: id(n), locale, name: text[key], description: null, slug, children });
    const body =
      url.pathname === "/categories"
        ? [node(1, "toys", "do-choi-khop-noi", [node(2, "dino", "khung-long")]), node(3, "decor", "trang-tri-ban")]
        : url.pathname === "/collections"
          ? [{ id: id(4), locale, name: text.winter, description: null, slug: "qua-mua-dong" }]
          : undefined;
    res.writeHead(body ? 200 : 404, { "content-type": "application/json" });
    res.end(JSON.stringify(body ?? { status: 404, title: "not_found", type: "about:blank" }));
  })
  .listen(port, "127.0.0.1");
