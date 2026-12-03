import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { APPS } from "../playwright.config";

// #519: khung shop + trang chủ khối hộp qua bff-shop thật tới stub catalog (e2e/catalog-stub.mjs) và stub localization.
const SHOP = APPS.shop;
const sizes = [
  { width: 375, height: 812, mobile: true },
  { width: 768, height: 1024, mobile: false },
  { width: 1280, height: 800, mobile: false },
  { width: 1920, height: 1080, mobile: false },
];

test("ac250_1 trang chủ hiện hộp danh mục và bộ sưu tập công khai theo locale của URL", async ({ page }) => {
  await page.goto(`${SHOP}/`);
  const categories = page.getByRole("region", { name: "Danh mục" });
  await expect(categories.getByRole("heading", { level: 3 })).toHaveText(["Đồ chơi khớp nối", "Trang trí bàn làm việc"]);
  await expect(page.getByRole("region", { name: "Bộ sưu tập" }).getByRole("heading", { name: "Quà mùa đông" })).toBeVisible();
  await page.getByRole("link", { name: "Xem danh mục" }).click();
  await expect(page).toHaveURL(`${SHOP}/#danh-muc`);

  await page.goto(`${SHOP}/en`);
  await expect(page.getByRole("region", { name: "Danh mục" }).getByRole("heading", { level: 3 }).first()).toHaveText("Articulated toys");
});

test("ac250_3 trang chủ: 4 cỡ màn hình × sáng/tối không cuộn ngang, điều hướng dưới chỉ trên mobile, header theo cỡ (ô tìm, giao diện, ngôn ngữ/tiền tệ từ laptop), axe không lỗi critical/serious", async ({ page }) => {
  await page.goto(`${SHOP}/`);
  for (const size of sizes)
    for (const colorScheme of ["light", "dark"] as const) {
      await page.setViewportSize(size);
      await page.emulateMedia({ colorScheme });
      // Chờ hiệu ứng hiện dần và chuyển màu chạy xong (bỏ qua hiệu ứng lặp vô hạn của cảnh nền, logo) rồi mới đo tương phản.
      await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== "running" || a.effect?.getTiming().iterations === Infinity));
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      const navigations = page.locator(`nav[aria-label="Điều hướng chính"]`); // header rồi điều hướng dưới; getByRole bỏ qua bản đang ẩn
      await expect(navigations.nth(size.mobile ? 1 : 0)).toBeVisible();
      await expect(navigations.nth(size.mobile ? 0 : 1)).toBeHidden();
      const laptop = size.width >= 1024;
      await expect(page.getByRole("searchbox", { name: "Tìm sản phẩm" })).toBeVisible({ visible: laptop });
      await expect(page.getByRole("button", { name: "Tìm sản phẩm" })).toBeVisible({ visible: !laptop });
      await expect(page.getByRole("button", { name: /^Giao diện:/ })).toBeVisible({ visible: laptop });
      await expect(page.getByRole("button", { name: /^Ngôn ngữ và tiền tệ:/ })).toBeVisible({ visible: laptop });
      await expect(page.getByRole("button", { name: "Tài khoản" })).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      const { violations } = await new AxeBuilder({ page }).analyze();
      expect(violations.filter((v) => v.impact === "critical" || v.impact === "serious").map((v) => `${size.width} ${colorScheme}: ${v.id} ${v.nodes.map((n) => n.target.join(" ") + " " + n.failureSummary).join("; ")}`)).toEqual([]);
    }
});

test("ac250_3 menu avatar đổi tiền tệ (ghi cookie) và ngôn ngữ (sang /en); ô tìm gửi GET q", async ({ page, context }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto(`${SHOP}/`);
  await page.getByRole("button", { name: "Tài khoản" }).click();
  await page.getByRole("menuitemradio", { name: /Đô la Mỹ/ }).click();
  expect((await context.cookies()).find((c) => c.name === "minibox_currency")?.value).toBe("USD");
  await page.getByRole("button", { name: "Tài khoản" }).click();
  await page.getByRole("menuitemradio", { name: /English/ }).click();
  await expect(page).toHaveURL(`${SHOP}/en`);
  // Stub localization chưa dịch shell.* nên /en dùng bản vi.
  await page.getByRole("button", { name: "Tìm sản phẩm" }).click();
  await page.getByRole("dialog").getByRole("searchbox").fill("den ngu");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(`${SHOP}/en/tim-kiem?q=den+ngu`);
});
