// @vitest-environment node
import { readFileSync } from "node:fs";
import { expect, test } from "vitest";
import { STORE_TEXT } from "./store-copy";

const seed = readFileSync(new URL("../../../../../backend/services/localization/database/scripts/migrations/0013_shop-store-messages.sql", import.meta.url), "utf8");
const rows = (locale: string) =>
  Object.fromEntries(
    [...seed.matchAll(/\(uuidv7\(\), 'shop', '([^']+)', '(\w+)', '((?:[^']|'')*)', /g)].filter((m) => m[2] === locale).map((m) => [m[1], m[3]!.replaceAll("''", "'")]),
  );

test("seed chuỗi khung shop và trang chủ: bản vi khớp mặc định, bản en đủ key", () => {
  expect(rows("vi")).toEqual(STORE_TEXT);
  expect(Object.keys(rows("en")).sort()).toEqual(Object.keys(STORE_TEXT).sort());
});
