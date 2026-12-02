// @vitest-environment node
import { readFileSync } from "node:fs";
import { expect, test } from "vitest";
import { AUTH_TEXT } from "./auth-copy";

const migration = (f: string) => readFileSync(new URL(`../../../../../../../../src/backend/services/localization/database/scripts/migrations/${f}`, import.meta.url), "utf8");
const seed = migration("0007_shop-auth-messages.sql") + "\n" + migration("0008_shop-social-login-messages.sql") + "\n" + migration("0010_shop-social-link-messages.sql");
const updates = migration("0009_shop-auth-hints-short.sql");
const text = "'((?:[^']|'')*)'";
const unquote = (s: string | undefined) => (s ?? "").replaceAll("''", "'");

/** Bản xuất bản theo locale sau khi chạy hết migration: INSERT của 0007/0008/0010, rồi UPDATE (key, locale, chữ cũ, chữ mới) của 0009. */
const rows = (locale: string) => {
  const result: Record<string, string> = Object.fromEntries(
    [...seed.matchAll(new RegExp(`\\(uuidv7\\(\\), 'shop', '([^']+)', '(\\w+)', ${text}, `, "g"))]
      .filter((m) => m[2] === locale)
      .map((m) => [m[1], unquote(m[3])]),
  );
  for (const m of updates.matchAll(new RegExp(`\\('([^']+)', '(\\w+)', ${text}, ${text}\\)`, "g"))) {
    if (m[2] !== locale) continue;
    expect(result[m[1]!], `0009 phải đổi đúng chữ cũ của ${m[1]}`).toBe(unquote(m[3]));
    result[m[1]!] = unquote(m[4]);
  }
  return result;
};

test("seed chuỗi xác thực shop: bản vi khớp mặc định trong auth-text, bản en đủ key", () => {
  expect(rows("vi")).toEqual(AUTH_TEXT);
  expect(Object.keys(rows("en")).sort()).toEqual(Object.keys(AUTH_TEXT).sort());
});
