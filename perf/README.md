# Đo hiệu năng (k6)

Ngưỡng theo `docs/technical-spec.md` §10: đọc p95 ≤ 300 ms; tìm kiếm p95 ≤ 300 ms với 5.000 SKU. Không đạt thì chuyển Meilisearch (§7.2).

## Tìm kiếm catalog (`perf/k6/search.js`)

1. Nạp 5.000 SKU demo lên dev/staging (production bị chặn):
   ```powershell
   $env:ENVIRONMENT = "staging"; node database/seed/run.mjs staging
   ```
   Seed chạy lại là no-op (đã có nhóm `demo-search`). Muốn xoá để nạp lại, xoá thủ công các dòng `demo-*` trên staging.
2. Chạy k6 (10 rps, 2 phút; đổi bằng `DURATION`):
   ```powershell
   New-Item -ItemType Directory -Force perf/reports | Out-Null  # handleSummary ghi báo cáo vào đây
   $env:BASE_URL = "https://<staging>"; k6 run perf/k6/search.js
   ```
   Kịch bản trộn cụm có/không dấu, lỗi gõ, SKU chính xác, bộ lọc và sắp xếp; 30% lượt gọi thêm `/search/facets`.
3. Báo cáo: k6 ghi `perf/reports/search-<thời điểm>.json` (thư mục này không commit). Dòng tóm tắt in ra stdout (`p95=… failed=…`). Đính tóm tắt và file vào issue #245 để tick AC `[manual]`.

k6 thoát khác 0 khi p95 > 300 ms, lỗi ≥ 1% hoặc check < 99%.
