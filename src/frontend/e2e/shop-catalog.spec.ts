import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { APPS } from "../playwright.config";

// #520: trang danh mục/bộ sưu tập qua bff-shop thật tới stub catalog (e2e/catalog-stub.mjs: /search lọc như catalog).
const SHOP = APPS.shop;
const sizes = [
  { width: 375, height: 812 },
  { width: 768, height: 1024 },
  { width: 1280, height: 800 },
  { width: 1920, height: 1080 },
];
const productNames = (page: import("@playwright/test").Page) => page.getByRole("main").getByRole("heading", { level: 3 });

test("ac250_1 từ trang chủ vào danh mục: sản phẩm của cả danh mục con, lối vào danh mục con; slug cũ 308; slug lạ 404; trang dựng tĩnh (ISR)", async ({ page, request }) => {
  await page.goto(`${SHOP}/`);
  await page.getByRole("region", { name: "Danh mục" }).getByRole("link", { name: /Đồ chơi khớp nối/ }).click();
  await expect(page).toHaveURL(`${SHOP}/danh-muc/do-choi-khop-noi`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Đồ chơi khớp nối");
  await expect(productNames(page)).toHaveText(["Khủng long T-Rex", "Rồng khớp nối"]);
  await expect(page.getByRole("navigation", { name: "Nhóm nhỏ trong hộp này" }).getByRole("link", { name: "Khủng long" })).toHaveAttribute("href", "/danh-muc/khung-long");
  await expect(page.getByRole("link", { name: /Khủng long T-Rex/ })).toHaveAttribute("href", "/san-pham/khung-long-t-rex");

  const moved = await request.get(`${SHOP}/danh-muc/do-choi`, { maxRedirects: 0 });
  expect(moved.status()).toBe(308);
  // Bản build lặp header Location (cùng giá trị) khi trang ISR chuyển hướng; trình duyệt vẫn theo đúng đích.
  expect(new Set(moved.headers().location?.split(", "))).toEqual(new Set(["/danh-muc/do-choi-khop-noi"]));
  await page.goto(`${SHOP}/danh-muc/do-choi`);
  await expect(page).toHaveURL(`${SHOP}/danh-muc/do-choi-khop-noi`);
  expect((await request.get(`${SHOP}/danh-muc/khong-co`)).status()).toBe(404);
  expect((await request.get(`${SHOP}/lung-tung/do-choi-khop-noi`)).status()).toBe(404);
  // Bản build (CI) phục vụ trang từ cache ISR; next dev luôn render lại nên không có header này.
  if (process.env.CI) {
    await request.get(`${SHOP}/danh-muc/do-choi-khop-noi`);
    expect((await request.get(`${SHOP}/danh-muc/do-choi-khop-noi`)).headers()["x-nextjs-cache"]).toMatch(/HIT|STALE/);
  }

  await page.goto(`${SHOP}/en/danh-muc/khung-long`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Dinosaurs");
  await expect(productNames(page)).toHaveText(["T-Rex dinosaur"]);
});

test("ac250_1 bộ sưu tập; bộ lọc ghi vào URL, lưới đổi theo, mở lại link giữ bộ lọc; xoá bộ lọc", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(`${SHOP}/bo-suu-tap/qua-mua-dong`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Quà mùa đông");
  await expect(productNames(page)).toHaveText(["Khủng long T-Rex", "Đèn ngủ gốm"]);
  const filters = page.getByRole("complementary", { name: "Bộ lọc" });
  await filters.getByRole("radio", { name: "Trang trí bàn làm việc" }).click();
  await expect(page).toHaveURL(/\?categoryId=/);
  await expect(productNames(page)).toHaveText(["Đèn ngủ gốm"]);

  await page.goto(`${SHOP}/danh-muc/do-choi-khop-noi`);
  await filters.getByRole("checkbox", { name: "Có sẵn để giao" }).click();
  await expect(page).toHaveURL(`${SHOP}/danh-muc/do-choi-khop-noi?inStock=true`);
  await expect(productNames(page)).toHaveText(["Khủng long T-Rex"]);
  await page.getByLabel("Sắp xếp").last().selectOption("price_desc");
  await expect(page).toHaveURL(`${SHOP}/danh-muc/do-choi-khop-noi?sort=price_desc&inStock=true`);
  await page.reload();
  await expect(productNames(page)).toHaveText(["Khủng long T-Rex"]);
  await expect(filters.getByRole("checkbox", { name: "Có sẵn để giao" })).toBeChecked();
  await filters.getByLabel("Từ").fill("300000");
  await filters.getByLabel("Từ").press("Enter");
  await expect(page.getByRole("heading", { name: "Chưa có sản phẩm phù hợp" })).toBeVisible();
  await page.getByRole("button", { name: "Xoá bộ lọc" }).click();
  await expect(page).toHaveURL(`${SHOP}/danh-muc/do-choi-khop-noi?sort=price_desc`);
  await expect(productNames(page)).toHaveText(["Rồng khớp nối", "Khủng long T-Rex"]);
});

test("ac250_3 trang danh mục: 4 cỡ × sáng/tối không cuộn ngang; dưới laptop bộ lọc ở sheet, từ laptop ở cột trái; axe không lỗi critical/serious", async ({ page }) => {
  await page.goto(`${SHOP}/danh-muc/do-choi-khop-noi`);
  for (const size of sizes)
    for (const colorScheme of ["light", "dark"] as const) {
      await page.setViewportSize(size);
      await page.emulateMedia({ colorScheme });
      await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== "running" || a.effect?.getTiming().iterations === Infinity));
      await expect(productNames(page).first()).toBeVisible();
      const laptop = size.width >= 1024;
      await expect(page.getByRole("complementary", { name: "Bộ lọc" })).toBeVisible({ visible: laptop });
      await expect(page.getByRole("button", { name: "Lọc và sắp xếp" })).toBeVisible({ visible: !laptop });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      const { violations } = await new AxeBuilder({ page }).analyze();
      expect(violations.filter((v) => v.impact === "critical" || v.impact === "serious").map((v) => `${size.width} ${colorScheme}: ${v.id} ${v.nodes.map((n) => n.target.join(" ") + " " + n.failureSummary).join("; ")}`)).toEqual([]);
    }
});

test("ac250_3 mobile: sheet Lọc và sắp xếp lọc tại chỗ, nút đáy đóng sheet với số sản phẩm, nút mở báo số bộ lọc đang bật", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto(`${SHOP}/danh-muc/do-choi-khop-noi`);
  await page.getByRole("button", { name: "Lọc và sắp xếp" }).click();
  const sheet = page.getByRole("dialog", { name: "Lọc và sắp xếp" });
  await sheet.getByRole("checkbox", { name: "In theo đơn" }).click();
  await expect(sheet.getByRole("button", { name: "Xem 2 sản phẩm" })).toBeVisible();
  const { violations } = await new AxeBuilder({ page }).include('[role="dialog"]').analyze();
  expect(violations.filter((v) => v.impact === "critical" || v.impact === "serious").map((v) => v.id)).toEqual([]);
  await sheet.getByRole("button", { name: "Xem 2 sản phẩm" }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByRole("button", { name: /Lọc và sắp xếp.*1 bộ lọc đang bật/ })).toBeVisible();
  await expect(page).toHaveURL(/needsPrint=true/);
});
