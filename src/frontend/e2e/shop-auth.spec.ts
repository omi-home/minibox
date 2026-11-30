import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, test } from "@playwright/test";
import { APPS, IDENTITY_FAKE } from "../playwright.config";
import { totp } from "./totp.mjs";

const SHOP = APPS.shop;
const PASSWORD = "Mat-khau-du-dai-1";

/** Thư mới nhất identity giả "gửi" tới email (thay hộp thư Mailpit khi e2e). */
const mail = async (to: string) => {
  const res = await fetch(`${IDENTITY_FAKE}/_mail?to=${encodeURIComponent(to)}`);
  expect(res.ok).toBe(true);
  return ((await res.json()) as { text: string }).text;
};

const login = async (page: Page, identifier: string, password = PASSWORD) => {
  await page.goto(`${SHOP}/login`);
  await page.getByLabel("Email hoặc tên đăng nhập").fill(identifier);
  await page.getByLabel(/^Mật khẩu/).fill(password);
  await page.getByRole("button", { name: "Đăng nhập" }).click();
};

test("ac247_1 ac247_2 khách đăng ký → nhận mã qua email → xác minh → đăng nhập; cookie phiên riêng shop httpOnly; Secure; SameSite=Lax", async ({ page, context }) => {
  const email = `khach-${Date.now()}@minibox.vn`;
  await page.goto(`${SHOP}/login`);
  await page.getByRole("link", { name: "Tạo tài khoản" }).click();
  await expect(page).toHaveURL(/\/register$/);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel(/^Mật khẩu/).fill("ngan-qua"); // 8 ký tự: trình duyệt chặn trước (minLength), không gọi BFF
  await page.getByRole("button", { name: "Tạo tài khoản" }).click();
  await expect(page).toHaveURL(/\/register$/);
  await page.getByLabel(/^Mật khẩu/).fill(PASSWORD);
  await page.getByRole("button", { name: "Tạo tài khoản" }).click();

  await expect(page).toHaveURL(/\/verify-email$/); // email không nằm trên URL
  await expect(page.getByLabel("Email")).toHaveValue(email);
  await page.getByLabel("Mã xác minh").fill("000000");
  await page.getByRole("button", { name: "Xác minh email" }).click();
  await expect(page.getByText(/Mã xác minh không đúng hoặc đã hết hạn/)).toBeVisible();
  const code = (await mail(email)).match(/Mã: (\d{6})/)![1]!;
  await page.getByLabel("Mã xác minh").fill(code);
  await page.getByRole("button", { name: "Xác minh email" }).click();
  await expect(page.getByText("Email đã được xác minh")).toBeVisible();

  await page.getByRole("link", { name: "Đăng nhập" }).click();
  await page.getByLabel("Email hoặc tên đăng nhập").fill(email);
  await page.getByLabel(/^Mật khẩu/).fill(PASSWORD);
  await page.getByRole("button", { name: "Đăng nhập" }).click();
  await expect(page).toHaveURL(`${SHOP}/`);
  const cookies = await context.cookies(SHOP);
  expect(cookies.find((c) => c.name === "__Host-minibox_shop")).toMatchObject({ httpOnly: true, secure: true, sameSite: "Lax", path: "/" });
  // Đã đăng nhập thì trang đăng nhập về trang chủ.
  await page.goto(`${SHOP}/login`);
  await expect(page).toHaveURL(`${SHOP}/`);
});

test("ac247_2 mở link xác minh trong email: tự xác minh, token bị xoá khỏi URL, trang không gửi Referer (247.9)", async ({ page }) => {
  const email = `link-${Date.now()}@minibox.vn`;
  await page.goto(`${SHOP}/register`);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel(/^Mật khẩu/).fill(PASSWORD);
  await page.getByRole("button", { name: "Tạo tài khoản" }).click();
  await expect(page).toHaveURL(/\/verify-email$/);

  await page.goto((await mail(email)).match(/Link: (\S+)/)![1]!);
  await expect(page.getByText("Email đã được xác minh")).toBeVisible();
  await expect(page).toHaveURL(`${SHOP}/verify-email`);
  await expect(page.locator('meta[name="referrer"]')).toHaveAttribute("content", "no-referrer");
  await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
  await expect(page).toHaveTitle("Xác minh email · Minibox");
});

test("ac247_5 quên mật khẩu → link trong email → đặt mật khẩu mới (token xoá khỏi URL) → đăng nhập bằng mật khẩu mới", async ({ page }) => {
  const email = `quen-${Date.now()}@minibox.vn`;
  await page.goto(`${SHOP}/register`);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel(/^Mật khẩu/).fill(PASSWORD);
  await page.getByRole("button", { name: "Tạo tài khoản" }).click();
  await expect(page).toHaveURL(/\/verify-email$/);

  await page.goto(`${SHOP}/login`);
  await page.getByRole("link", { name: "Quên mật khẩu?" }).click();
  await expect(page).toHaveURL(/\/forgot-password$/);
  await page.getByLabel("Email").fill(email);
  await page.getByRole("button", { name: "Gửi link đặt lại" }).click();
  await expect(page.getByText("Đã gửi yêu cầu")).toBeVisible();

  await page.goto((await mail(email)).match(/Link: (\S+)/)![1]!);
  await expect(page).toHaveURL(`${SHOP}/reset-password`);
  await page.getByLabel(/^Mật khẩu mới/).fill("Mat-khau-moi-de-nho");
  await page.getByRole("button", { name: "Đặt mật khẩu mới" }).click();
  await expect(page.getByText("Đã đặt mật khẩu mới")).toBeVisible();

  await login(page, email);
  await expect(page.getByText(/Sai email\/tên đăng nhập hoặc mật khẩu/)).toBeVisible();
  await login(page, email, "Mat-khau-moi-de-nho");
  await expect(page).toHaveURL(`${SHOP}/`);
});

test("ac247_5 mở trang đặt lại không có token: báo link chưa đầy đủ và dẫn tới yêu cầu link mới", async ({ page }) => {
  await page.goto(`${SHOP}/reset-password`);
  await expect(page.getByText("Link đặt lại chưa đầy đủ")).toBeVisible();
  await expect(page.getByRole("link", { name: "Yêu cầu link mới" })).toHaveAttribute("href", "/forgot-password");
});

test("ac247_4 khách đã bật MFA: sau mật khẩu phải nhập mã mới vào được; chưa nhập mã thì chưa coi là đăng nhập (247.18)", async ({ page }) => {
  await login(page, "khach-mfa@minibox.vn");
  await expect(page).toHaveURL(/\/login\/mfa$/);
  // Phiên chờ MFA chưa phải đăng nhập: vẫn mở được trang đăng nhập.
  await page.goto(`${SHOP}/login`);
  await expect(page).toHaveURL(/\/login$/);
  await page.goto(`${SHOP}/login/mfa`);
  await page.getByLabel(/Mã xác thực/).fill("000000");
  await page.getByRole("button", { name: "Xác minh" }).click();
  await expect(page.getByText(/Mã xác thực không đúng/)).toBeVisible();
  await page.getByLabel(/Mã xác thực/).fill(totp("JBSWY3DPEHPK3PXP", Math.floor(Date.now() / 30_000)));
  await page.getByRole("button", { name: "Xác minh" }).click();
  await expect(page).toHaveURL(`${SHOP}/`);
});

/** Đăng nhập Google qua provider giả (SHOP_OAUTH_FAKE=1): trang provider hỏi email rồi chuyển về callback của shop. */
const google = async (page: Page, email: string) => {
  await page.goto(`${SHOP}/login`);
  await page.getByRole("link", { name: "Tiếp tục với Google" }).click();
  await page.getByLabel("Email").fill(email);
  await page.getByRole("button", { name: "Đồng ý" }).click();
};

/** Tài khoản mật khẩu mới đã xác minh email. */
const registered = async (page: Page) => {
  const email = `lien-ket-${Date.now()}-${Math.floor(Math.random() * 1e6)}@minibox.vn`;
  await page.request.post(`${SHOP}/api/auth/register`, { data: { email, password: PASSWORD }, headers: { origin: SHOP } });
  const code = /Mã: (\d{6})/.exec(await mail(email))![1];
  await page.request.post(`${SHOP}/api/auth/verify-email`, { data: { email, code }, headers: { origin: SHOP } });
  return email;
};

test("ac248_2 ac248_3 email Google trùng tài khoản có sẵn: không tự gộp, nhập mã gửi email của tài khoản để liên kết; lần sau Google vào thẳng", async ({ page, context }) => {
  const email = await registered(page);
  await google(page, email);
  await expect(page).toHaveURL(/\/login\/link$/);
  await expect(page.getByRole("heading", { level: 1, name: "Liên kết tài khoản" })).toBeVisible();
  expect((await context.cookies()).some((c) => c.name === "__Host-minibox_shop")).toBe(false);

  await page.getByRole("button", { name: "Gửi mã qua email" }).click();
  await expect(page.getByText("Đã gửi mã 6 số")).toBeVisible();
  await page.getByLabel("Mã xác minh").fill("000000");
  await page.getByRole("button", { name: "Xác minh và liên kết" }).click();
  await expect(page.getByText("Mã không đúng hoặc yêu cầu liên kết đã hết hạn")).toBeVisible();
  await page.getByLabel("Mã xác minh").fill(/Mã xác minh: (\d{6})/.exec(await mail(email))![1]!);
  await page.getByRole("button", { name: "Xác minh và liên kết" }).click();
  await expect(page).toHaveURL(`${SHOP}/`);
  expect((await context.cookies()).some((c) => c.name === "__Host-minibox_link")).toBe(false);

  await context.clearCookies();
  await google(page, email);
  await expect(page).toHaveURL(`${SHOP}/`);
});

test("ac248_3 liên kết bằng cách đăng nhập tài khoản có sẵn trên trang liên kết; không có yêu cầu liên kết thì về trang đăng nhập", async ({ page, context }) => {
  await page.goto(`${SHOP}/login/link`);
  await expect(page).toHaveURL(/\/login\?error=oauth_state$/);

  const email = await registered(page);
  await google(page, email);
  await page.getByLabel("Email hoặc tên đăng nhập").fill(email);
  await page.getByLabel(/^Mật khẩu/).fill(PASSWORD);
  await page.getByRole("button", { name: "Đăng nhập và liên kết" }).click();
  await expect(page).toHaveURL(`${SHOP}/`);

  await context.clearCookies();
  await google(page, email);
  await expect(page).toHaveURL(`${SHOP}/`);
});

test("trang nhập mã MFA khi không có phiên chờ thì về trang đăng nhập", async ({ page }) => {
  await page.goto(`${SHOP}/login/mfa`);
  await expect(page).toHaveURL(/\/login$/);
});

test("đường dẫn tiếng Việt cũ của trang xác thực đã bỏ, trả 404 (không redirect)", async ({ request }) => {
  for (const old of ["/dang-ky", "/dang-nhap", "/dang-nhap/xac-thuc", "/dang-nhap/lien-ket", "/xac-minh-email", "/quen-mat-khau", "/dat-lai-mat-khau", "/en/dang-nhap"])
    expect((await request.get(`${SHOP}${old}`, { maxRedirects: 0 })).status(), old).toBe(404);
});

// Checklist design system mục 8: 4 cỡ × sáng/tối, axe không lỗi critical/serious, không cuộn ngang.
const pages = ["/register", "/login", "/verify-email", "/forgot-password", "/reset-password"];
const sizes = [
  { width: 375, height: 812 },
  { width: 768, height: 1024 },
  { width: 1280, height: 800 },
  { width: 1920, height: 1080 },
];
for (const path of [...pages, "/login/link"])
  test(`trang ${path}: 4 cỡ màn hình × sáng/tối không cuộn ngang, axe không lỗi critical/serious`, async ({ page }) => {
    if (path === "/login/link") await google(page, await registered(page));
    else await page.goto(`${SHOP}${path}`);
    await expect(page.locator(".intro")).toHaveCount(0); // mở màn (hộp in, các phần bay vào thẻ) đã xong
    for (const size of sizes)
      for (const colorScheme of ["light", "dark"] as const) {
        await page.setViewportSize(size);
        await page.emulateMedia({ colorScheme });
        // Chờ hiệu ứng hiện dần và chuyển màu sáng/tối chạy xong (bỏ qua hiệu ứng lặp vô hạn của cảnh nền) rồi mới đo tương phản.
        await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== "running" || a.effect?.getTiming().iterations === Infinity));
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
        const { violations } = await new AxeBuilder({ page }).analyze();
        expect(violations.filter((v) => v.impact === "critical" || v.impact === "serious").map((v) => `${size.width} ${colorScheme}: ${v.id} ${v.nodes.map((n) => n.target.join(" ") + " " + n.failureSummary).join("; ")}`)).toEqual([]);
      }
  });

test("điểm nhấn đăng ký: mở màn hộp in rồi mở nắp, mỗi bước điền mở khoá một ưu đãi; nút hiện mật khẩu đổi kiểu ô", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`${SHOP}/register`);
  await expect(page.getByRole("status").filter({ hasText: "Box đã mở" })).toBeVisible();
  await expect(page.locator(".intro")).toHaveCount(0);
  const count = page.getByRole("status").filter({ hasText: "đã mở khoá" });
  await expect(count).toContainText("0/4 đã mở khoá");
  await page.getByLabel("Email").fill("in-thu@minibox.vn");
  await expect(count).toContainText("1/4 đã mở khoá");
  const password = page.getByLabel(/^Mật khẩu/);
  await password.fill("Mat-kh");
  await expect(count).toContainText("2/4 đã mở khoá");
  await password.fill("Mat-khau-du");
  await expect(count).toContainText("3/4 đã mở khoá");
  await expect(password).toHaveAttribute("type", "password");
  await page.getByRole("button", { name: "Hiện mật khẩu" }).click();
  await expect(password).toHaveAttribute("type", "text");
  await page.getByRole("button", { name: "Ẩn mật khẩu" }).click();
  await expect(password).toHaveAttribute("type", "password");
});

test("đổi ngôn ngữ chuyển sang /<locale>/… (html lang đúng), đổi sáng/tối giữ sau khi tải lại", async ({ page, context }) => {
  await page.goto(`${SHOP}/login`);
  await page.getByRole("button", { name: /^Ngôn ngữ và vùng/ }).click();
  await page.getByRole("menuitemradio", { name: /English/ }).click();
  await expect(page).toHaveURL(`${SHOP}/en/login`);
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(page.getByRole("link", { name: /Quên mật khẩu|Forgot/ })).toHaveAttribute("href", "/en/forgot-password");

  const toggle = page.getByRole("button", { name: /^Giao diện/ });
  await toggle.click(); // system → light
  await toggle.click(); // light → dark
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  expect((await context.cookies(SHOP)).find((c) => c.name === "minibox_theme")?.value).toBe("dark");
});
