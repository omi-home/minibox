import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { APPS } from "../playwright.config";

// #521: trang sản phẩm qua bff-shop thật tới stub catalog/content (e2e/catalog-stub.mjs) và stub localization (tỷ giá).
const SHOP = APPS.shop;
const PRODUCT = `${SHOP}/san-pham/den-ngu-gom`;
const sizes = [
  { width: 375, height: 812 },
  { width: 768, height: 1024 },
  { width: 1280, height: 800 },
  { width: 1920, height: 1080 },
];

test("ac250_2 trang sản phẩm: giá, nhãn có sẵn/có file, thông số, cảnh báo an toàn; biến thể chưa có giá không chọn được; đổi biến thể đổi giá và nhãn", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(PRODUCT);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Đèn ngủ gốm");
  const header = page.locator("header", { has: page.getByRole("heading", { level: 1 }) });
  await expect(header).toContainText("90.000");
  await expect(header.getByText("Có sẵn")).toBeVisible();
  await expect(header.getByText("Có file in 3D")).toBeVisible();
  const safety = page.getByRole("alert").filter({ hasText: "Lưu ý an toàn" });
  await expect(safety).toContainText("Không để trẻ dưới 3 tuổi chơi một mình.");
  await expect(safety).toContainText("Men gốm không chì");
  const specs = page.getByRole("region", { name: "Thông số" });
  await expect(specs).toContainText("LAMP-USB");
  await expect(specs).toContainText("Gốm");
  await expect(specs).toContainText("18 cm");
  await expect(page.getByRole("navigation", { name: "Đường dẫn" }).getByRole("link", { name: "Trang trí bàn làm việc" })).toHaveAttribute("href", "/danh-muc/trang-tri-ban");

  const picker = page.getByRole("radiogroup", { name: "Nguồn điện" });
  await expect(picker.getByRole("radio", { name: /Năng lượng mặt trời/ })).toBeDisabled();
  await picker.getByRole("radio", { name: /Pin sạc/ }).click();
  await expect(header).toContainText("120.000");
  await expect(header.getByText("In theo đơn")).toBeVisible();
  await expect(header.getByText("Có file in 3D")).toBeHidden();
  await expect(page.getByRole("button", { name: "Thêm vào giỏ" }).first()).toBeEnabled();
});

test("ac250_2 sản phẩm hai thuộc tính (cỡ × màu): giá trị không còn biến thể mua được bị khoá; chọn màu chỉ có ở cỡ khác thì tự đổi cỡ", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(`${SHOP}/san-pham/khung-long-t-rex`);
  const size = page.getByRole("radiogroup", { name: "Cỡ" });
  const color = page.getByRole("radiogroup", { name: "Màu" });
  await expect(size.getByRole("radio", { name: /^L/ })).toBeDisabled();
  await expect(color.getByRole("radio", { name: /Vàng/ })).toBeDisabled();
  await expect(size.getByRole("radio", { name: "S" })).toBeChecked();
  await expect(color.getByRole("radio", { name: "Xanh lá" })).toBeChecked();
  await color.getByRole("radio", { name: "Tím" }).click();
  await expect(size.getByRole("radio", { name: "M" })).toBeChecked(); // chỉ có Tím-M
  const header = page.locator("header", { has: page.getByRole("heading", { level: 1 }) });
  await expect(header).toContainText("160.000");
  await expect(header.getByText("In theo đơn")).toBeVisible();
  await size.getByRole("radio", { name: "S" }).click();
  await expect(color.getByRole("radio", { name: "Xanh lá" })).toBeChecked(); // S chỉ còn Xanh lá mua được
  await expect(header).toContainText("120.000");
});

test("ac250_2 chọn USD ở header: giá kèm số quy đổi ghi rõ ước tính; slug cũ 308; bản en theo locale của trang", async ({ page, request }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(PRODUCT);
  await page.getByRole("button", { name: /^Ngôn ngữ và tiền tệ/ }).click();
  await page.getByRole("menuitemradio", { name: /Đô la Mỹ/ }).click();
  await expect(page.getByText(/≈ 3,60\sUS\$/).first()).toBeVisible();
  await expect(page.getByText(/Quy đổi ước tính, thanh toán bằng VND/).first()).toBeVisible();

  const moved = await request.get(`${SHOP}/san-pham/den-ngu`, { maxRedirects: 0 });
  expect(moved.status()).toBe(308);
  expect(new Set(moved.headers().location?.split(", "))).toEqual(new Set(["/san-pham/den-ngu-gom"]));
  expect((await request.get(`${SHOP}/san-pham/khong-co`)).status()).toBe(404);

  // Stub localization chưa có route.* bản en nên tiền tố rơi về bản vi (san-pham).
  await page.goto(`${SHOP}/en/san-pham/ceramic-night-lamp`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Ceramic night lamp");
  await expect(page.getByRole("radiogroup", { name: "Power source" })).toBeVisible();
});

test("ac250_3 trang sản phẩm: 4 cỡ × sáng/tối không cuộn ngang; mobile nút mua dính đáy trên điều hướng dưới, chọn biến thể bằng sheet; axe không lỗi critical/serious", async ({ page }) => {
  await page.goto(PRODUCT);
  for (const size of sizes)
    for (const colorScheme of ["light", "dark"] as const) {
      await page.setViewportSize(size);
      await page.emulateMedia({ colorScheme });
      await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== "running" || a.effect?.getTiming().iterations === Infinity));
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      const mobile = size.width < 640;
      await expect(page.getByRole("button", { name: "Đổi biến thể" })).toBeVisible({ visible: mobile });
      await expect(page.getByRole("radiogroup", { name: "Nguồn điện" })).toBeVisible({ visible: !mobile });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      const { violations } = await new AxeBuilder({ page }).analyze();
      expect(violations.filter((v) => v.impact === "critical" || v.impact === "serious").map((v) => `${size.width} ${colorScheme}: ${v.id} ${v.nodes.map((n) => n.target.join(" ")).join("; ")}`)).toEqual([]);
    }

  await page.setViewportSize({ width: 375, height: 812 });
  const buy = page.getByRole("button", { name: "Thêm vào giỏ" }).last();
  const nav = page.getByRole("navigation", { name: "Điều hướng chính" });
  const [buyBox, navBox] = [await buy.boundingBox(), await nav.boundingBox()];
  expect(buyBox && navBox && buyBox.y + buyBox.height <= navBox.y + 1 && buyBox.y > 812 - 220).toBe(true); // trong tầm ngón cái, ngay trên điều hướng dưới
  await page.getByRole("button", { name: "Đổi biến thể" }).click();
  const sheet = page.getByRole("dialog", { name: "Chọn biến thể" });
  await sheet.getByRole("radio", { name: /Pin sạc/ }).click();
  await expect(sheet).toContainText("120.000");
  const { violations } = await new AxeBuilder({ page }).include('[role="dialog"]').analyze();
  expect(violations.filter((v) => v.impact === "critical" || v.impact === "serious").map((v) => v.id)).toEqual([]);
  await sheet.getByRole("button", { name: "Xong" }).click();
  await expect(sheet).toBeHidden();
  await expect(page.getByText("Đang chọn: Pin sạc")).toBeVisible();
});
