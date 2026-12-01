import { createCipheriv, randomBytes } from "node:crypto";
import type { Page } from "@playwright/test";
import { E2E_ADMIN_SESSION_KEY } from "../playwright.config";

/** Cookie phiên của bff-admin (src/backend/bff/admin/internal/api/session.go). */
const SESSION_COOKIE = "__Host-minibox_admin";

/**
 * Niêm phong phiên giống bff-admin: AES-256-GCM, AAD là tên cookie, giá trị base64url của nonce | tag | bản mã.
 *
 * @param session - Phiên giả.
 * @returns Giá trị cookie bff-admin (cùng khoá e2e) đọc được.
 */
const seal = (session: object) => {
  const iv = randomBytes(12);
  const cipher = createCipheriv("aes-256-gcm", Buffer.from(E2E_ADMIN_SESSION_KEY, "base64"), iv).setAAD(Buffer.from(SESSION_COOKIE));
  const data = Buffer.concat([cipher.update(JSON.stringify(session), "utf8"), cipher.final()]);
  return Buffer.concat([iv, cipher.getAuthTag(), data]).toString("base64url");
};

/**
 * Đăng nhập admin giả: cookie phiên mang access token có `perms` (bff-admin không kiểm chữ ký, quyền chỉ dùng lọc menu).
 *
 * @param page - Trang Playwright.
 * @param perms - Phạm vi → mã quyền.
 */
export const signIn = async (page: Page, perms: Record<string, string[]>) => {
  const far = new Date(Date.now() + 36e5).toISOString();
  const value = seal({
    accessToken: `h.${Buffer.from(JSON.stringify({ sub: "e2e", perms })).toString("base64url")}.s`,
    accessTokenExpiresAt: far,
    refreshToken: "e2e",
    refreshTokenExpiresAt: far,
    authMethods: ["pwd", "mfa"],
  });
  await page.context().addCookies([{ name: SESSION_COOKIE, value, domain: "localhost", path: "/", secure: true, httpOnly: true }]);
};
