// @vitest-environment node
import { readFileSync } from "node:fs";
import { expect, test } from "vitest";
import { AUTH_TEXT } from "./auth-copy";

const seed = ["0007_shop-auth-messages.sql", "0008_shop-social-login-messages.sql"]
  .map((f) => readFileSync(new URL(`../../../../../database/schemas/localization/scripts/migrations/${f}`, import.meta.url), "utf8"))
  .join("\n");

/** Bản xuất bản trong seed theo locale: key → chuỗi. */
const rows = (locale: string) =>
  Object.fromEntries(
    [...seed.matchAll(/\(uuidv7\(\), 'shop', '([^']+)', '(\w+)', '((?:[^']|'')*)', /g)]
      .filter((m) => m[2] === locale)
      .map((m) => [m[1], (m[3] ?? "").replaceAll("''", "'")]),
  );

test("seed chuỗi xác thực shop: bản vi khớp mặc định trong auth-text, bản en đủ key", () => {
  expect(rows("vi")).toEqual(AUTH_TEXT);
  expect(Object.keys(rows("en")).sort()).toEqual(Object.keys(AUTH_TEXT).sort());
});
