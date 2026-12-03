// @vitest-environment node
import { readFileSync } from "node:fs";
import { expect, test } from "vitest";
import { STORE_TEXT } from "./store-copy";

const migrations = "../../../../../backend/services/localization/database/scripts/migrations/";
const seed = ["0013_shop-store-messages.sql", "0014_shop-catalog-messages.sql", "0015_shop-product-messages.sql"].map((name) => readFileSync(new URL(migrations + name, import.meta.url), "utf8")).join("\n");
const rows = (locale: string) =>
  Object.fromEntries(
    [...seed.matchAll(/\(uuidv7\(\), 'shop', '([^']+)', '(\w+)', '((?:[^']|'')*)', /g)].filter((m) => m[2] === locale).map((m) => [m[1], m[3]!.replaceAll("''", "'")]),
  );

test("seed chuỗi khung shop, trang chủ và trang danh mục: bản vi khớp mặc định, bản en đủ key", () => {
  expect(rows("vi")).toEqual(STORE_TEXT);
  expect(Object.keys(rows("en")).sort()).toEqual(Object.keys(STORE_TEXT).sort());
});
