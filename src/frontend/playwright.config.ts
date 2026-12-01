import { defineConfig, devices } from "@playwright/test";

/** Khóa phiên admin chỉ dùng cho e2e (base64 32 byte), để test tự niêm phong cookie phiên; không dùng ở môi trường thật. */
export const E2E_ADMIN_SESSION_KEY = Buffer.alloc(32, 7).toString("base64");

/** Khóa phiên shop chỉ dùng cho e2e (base64 32 byte). */
export const E2E_SHOP_SESSION_KEY = Buffer.alloc(32, 9).toString("base64");

/** Cổng next dev của từng app khi chạy e2e. */
export const APPS = { shop: "http://localhost:3100", admin: "http://localhost:3101" } as const;

/** Stub service localization (e2e/localization-stub.mjs) mà BFF hai app gọi. */
export const LOCALIZATION_STUB = "http://127.0.0.1:3102";

/** Identity giả (e2e/fake-identity.mjs, dữ liệu trong bộ nhớ) mà BFF admin và shop gọi; hộp thư giả ở `GET /_mail?to=`. */
export const IDENTITY_FAKE = "http://127.0.0.1:3103";

/** bff-admin (Go, src/backend) mà app admin gọi; chạy bằng `go run`, dùng identity giả và stub localization. */
export const BFF_ADMIN = "http://127.0.0.1:3104";

// E2E (spec §9.3): mỗi app chạy next dev; test tự chọn app bằng URL tuyệt đối trong APPS.
export default defineConfig({
  testDir: "e2e",
  testIgnore: "smoke/**", // chạy trên stack Compose thật: node scripts/smoke.mjs (playwright.smoke.config.ts)
  timeout: 60_000,
  workers: 1,
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? "list" : "line",
  // Trình duyệt tiếng Việt: admin chọn ngôn ngữ theo Accept-Language khi chưa có cookie.
  use: { trace: "retain-on-failure", locale: "vi-VN" },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    { command: `node e2e/localization-stub.mjs ${new URL(LOCALIZATION_STUB).port}`, url: `${LOCALIZATION_STUB}/locales`, reuseExistingServer: !process.env.CI },
    // Không dùng lại server cũ: tài khoản giả giữ trạng thái MFA trong bộ nhớ.
    { command: "node e2e/fake-identity.mjs", port: Number(new URL(IDENTITY_FAKE).port), env: { PORT: new URL(IDENTITY_FAKE).port } },
    {
      command: "go run ./bff/admin/cmd/bff-admin",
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
    ...Object.entries(APPS).map(([app, url]) => ({
      command: `pnpm -C apps/${app} exec next dev -p ${new URL(url).port}`,
      url: `${url}/design`,
      timeout: 180_000,
      reuseExistingServer: !process.env.CI,
      // TTL cache 1 ms: thấy ngay ngôn ngữ/chuỗi vừa đổi qua admin (e2e không có RabbitMQ báo MessagesPublished).
      env: {
        LOCALIZATION_URL: LOCALIZATION_STUB,
        LOCALIZATION_CACHE_TTL_MS: "1",
        IDENTITY_URL: IDENTITY_FAKE,
        ...(app === "admin" ? { BFF_ADMIN_URL: BFF_ADMIN } : { SHOP_SESSION_KEY: E2E_SHOP_SESSION_KEY, SHOP_ORIGIN: url, SHOP_OAUTH_FAKE: "1" }),
      },
    })),
  ],
});
