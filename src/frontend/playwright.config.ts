import { tmpdir } from "node:os";
import { join } from "node:path";
import { defineConfig, devices } from "@playwright/test";

/** Khóa phiên admin chỉ dùng cho e2e (base64 32 byte), để test tự niêm phong cookie phiên; không dùng ở môi trường thật. */
export const E2E_ADMIN_SESSION_KEY = Buffer.alloc(32, 7).toString("base64");

/** Khóa phiên shop chỉ dùng cho e2e (base64 32 byte), của bff-shop. */
export const E2E_SHOP_SESSION_KEY = Buffer.alloc(32, 9).toString("base64");

/** Cổng app Next của từng app khi chạy e2e. */
export const APPS = { shop: "http://localhost:3100", admin: "http://localhost:3101" } as const;

/** Stub service localization (e2e/localization-stub.mjs) mà BFF hai app gọi. */
export const LOCALIZATION_STUB = "http://127.0.0.1:3102";

/** Identity giả (e2e/fake-identity.mjs, dữ liệu trong bộ nhớ) mà BFF admin và shop gọi; hộp thư giả ở `GET /_mail?to=`. */
export const IDENTITY_FAKE = "http://127.0.0.1:3103";

/** bff-admin (Go, src/backend) mà app admin gọi; dùng identity giả và stub localization. */
export const BFF_ADMIN = "http://127.0.0.1:3104";

/** Stub route công khai của catalog và `GET /media` của content (e2e/catalog-stub.mjs) mà bff-shop gọi. */
export const CATALOG_STUB = "http://127.0.0.1:3106";

/** bff-shop (Go) mà app shop gọi; cache chuỗi 1 ms để thấy ngay chuỗi vừa xuất bản qua admin (e2e không có RabbitMQ). */
export const BFF_SHOP = "http://127.0.0.1:3105";

/**
 * Chỉ chụp ảnh chuẩn `/design` (scripts/design-snapshots.mjs, container chỉ có src/frontend): bỏ stub, identity giả và BFF Go
 * (`cwd: ../backend` không có trong container), trang `/design` không gọi BFF.
 */
const DESIGN_ONLY = !!process.env.E2E_DESIGN_ONLY;

/** CI chạy bản build (next build + next start, BFF build thành binary) thay next dev/go run (#636); máy dev giữ next dev. */
const CI = !!process.env.CI;
const BIN = join(tmpdir(), "minibox-e2e");

/** Lệnh chạy BFF Go: CI build binary (dùng cache Go của job) rồi chạy; máy dev `go run`. */
const bff = (app: "admin" | "shop") => {
  const output = join(BIN, `bff-${app}${process.platform === "win32" ? ".exe" : ""}`);
  return CI ? `go build -o "${output}" ./bff/${app}/cmd/bff-${app} && "${output}"` : `go run ./bff/${app}/cmd/bff-${app}`;
};

/**
 * Lệnh chạy app Next: CI build rồi next start (cache .next/cache ở job CI); máy dev next dev. Trước khi start xoá fetch cache
 * (.next/cache/fetch-cache): cache khôi phục từ lần chạy trước còn giữ dữ liệu BFF cũ (vd. locale ja đã bật) và Next trả bản cũ một lần.
 */
const next = (app: string, port: string) =>
  CI
    ? `pnpm -C apps/${app} build && node -e "require('node:fs').rmSync('apps/${app}/.next/cache/fetch-cache', { recursive: true, force: true })" && pnpm -C apps/${app} exec next start -p ${port}`
    : `pnpm -C apps/${app} exec next dev -p ${port}`;

// E2E (spec §9.3): test tự chọn app bằng URL tuyệt đối trong APPS. Test chạy song song (mỗi test một context, tài khoản/email
// riêng); localization.spec thêm locale vào stub dùng chung (đổi thanh ngôn ngữ mọi trang) nên chạy riêng sau cùng.
// ponytail: một job CI, chưa chia --shard (50 test ≈ 2 phút với 4 worker); chia shard + job tổng hợp khi e2e vượt 5 phút.
export default defineConfig({
  testDir: "e2e",
  testIgnore: "smoke/**", // chạy trên stack Compose thật: node scripts/smoke.mjs (playwright.smoke.config.ts)
  timeout: 60_000,
  fullyParallel: true,
  workers: CI ? 4 : undefined,
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? "list" : "line",
  // Trình duyệt tiếng Việt: admin chọn ngôn ngữ theo Accept-Language khi chưa có cookie.
  use: { trace: "retain-on-failure", locale: "vi-VN" },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] }, testIgnore: ["smoke/**", "localization.spec.ts"] },
    { name: "chromium-locale", use: { ...devices["Desktop Chrome"] }, testMatch: "localization.spec.ts", dependencies: ["chromium"] },
  ],
  webServer: (() => {
    const servers = [
    { command: `node e2e/localization-stub.mjs ${new URL(LOCALIZATION_STUB).port}`, url: `${LOCALIZATION_STUB}/locales`, reuseExistingServer: !process.env.CI },
    { command: `node e2e/catalog-stub.mjs ${new URL(CATALOG_STUB).port}`, url: `${CATALOG_STUB}/collections`, reuseExistingServer: !process.env.CI },
    // Không dùng lại server cũ: tài khoản giả giữ trạng thái MFA trong bộ nhớ.
    { command: "node e2e/fake-identity.mjs", port: Number(new URL(IDENTITY_FAKE).port), env: { PORT: new URL(IDENTITY_FAKE).port } },
    {
      command: bff("admin"),
      cwd: "../backend",
      url: `${BFF_ADMIN}/health/live`,
      timeout: 180_000,
      reuseExistingServer: !process.env.CI,
      env: {
        BFF_ADDRESS: new URL(BFF_ADMIN).host,
        IDENTITY_URL: IDENTITY_FAKE,
        LOCALIZATION_URL: LOCALIZATION_STUB,
        ADMIN_SESSION_KEY: E2E_ADMIN_SESSION_KEY,
        ADMIN_ORIGIN: APPS.admin,
      },
    },
    {
      command: bff("shop"),
      cwd: "../backend",
      url: `${BFF_SHOP}/health/live`,
      timeout: 180_000,
      reuseExistingServer: !process.env.CI,
      env: {
        BFF_ADDRESS: new URL(BFF_SHOP).host,
        IDENTITY_URL: IDENTITY_FAKE,
        LOCALIZATION_URL: LOCALIZATION_STUB,
        CATALOG_URL: CATALOG_STUB,
        CONTENT_URL: CATALOG_STUB, // stub catalog trả luôn GET /media của content
        SHOP_SESSION_KEY: E2E_SHOP_SESSION_KEY,
        SHOP_ORIGIN: APPS.shop,
        SHOP_OAUTH_FAKE: "1",
        MESSAGES_CACHE_TTL: "1ms",
      },
    },
    ...Object.entries(APPS).map(([app, url]) => ({
      command: next(app, new URL(url).port),
      url: `${url}/design`,
      timeout: 300_000,
      reuseExistingServer: !process.env.CI,
      env: app === "admin" ? { BFF_ADMIN_URL: BFF_ADMIN } : { BFF_SHOP_URL: BFF_SHOP, SHOP_REVALIDATE_SECONDS: "1" },
    })),
    ];
    return DESIGN_ONLY ? servers.filter((server) => server.command.includes("next ")) : servers;
  })(),
});
