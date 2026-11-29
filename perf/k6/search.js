// Đo tìm kiếm catalog (spec §7.2, §10): 10 rps trong 2 phút, p95 ≤ 300 ms với 5.000 SKU (seed: database/seed/demo/10_catalog-search-5000.sql).
// Chạy: BASE_URL=https://staging.example k6 run perf/k6/search.js   (xem perf/README.md)
import http from "k6/http";
import { check } from "k6";

const BASE_URL = __ENV.BASE_URL;
if (!BASE_URL) throw new Error("Thiếu BASE_URL (vd. https://staging.minibox.example)");

export const options = {
  scenarios: {
    search: { executor: "constant-arrival-rate", rate: 10, timeUnit: "1s", duration: __ENV.DURATION || "2m", preAllocatedVUs: 20, maxVUs: 50 },
  },
  thresholds: {
    http_req_duration: ["p(95)<=300"],
    http_req_failed: ["rate<0.01"],
    checks: ["rate>0.99"],
  },
};

// Cụm tìm có/không dấu, lỗi gõ một ký tự, SKU chính xác, kèm bộ lọc và sắp xếp.
const QUERIES = [
  "q=den%20ngu",
  "q=%C4%91%C3%A8n%20ng%E1%BB%A7",
  "q=den%20nggu",
  "q=mo%20hinh%20robot%20gom",
  "q=hop%20dung%20but&sort=price_asc",
  "q=khung%20anh&inStock=true&sort=newest",
  "q=moc%20khoa&minPrice=100000&maxPrice=500000",
  "q=DEMO-00042",
  "q=demo-02500",
  "q=chau%20cay&needsPrint=true",
];

export default function () {
  const q = QUERIES[Math.floor(Math.random() * QUERIES.length)];
  const hits = http.get(`${BASE_URL}/search?${q}`, { tags: { name: "search" } });
  const facets = Math.random() < 0.3 ? http.get(`${BASE_URL}/search/facets?${q}`, { tags: { name: "facets" } }) : null;
  check(hits, { "search 200": (r) => r.status === 200 });
  if (facets) check(facets, { "facets 200": (r) => r.status === 200 });
}

// Lưu báo cáo JSON để đính kèm AC [manual] của #245.
export function handleSummary(data) {
  const stamp = new Date().toISOString().replace(/[:.]/g, "-");
  return { [`perf/reports/search-${stamp}.json`]: JSON.stringify(data, null, 2), stdout: textSummary(data) };
}

function textSummary(data) {
  const d = data.metrics.http_req_duration.values;
  return `p95=${d["p(95)"].toFixed(1)}ms avg=${d.avg.toFixed(1)}ms max=${d.max.toFixed(1)}ms rps=${data.metrics.http_reqs.values.rate.toFixed(1)} failed=${(data.metrics.http_req_failed.values.rate * 100).toFixed(2)}%\n`;
}
