// Chạy sau build backend (contracts/openapi vừa sinh lại). Cần Docker cho oasdiff.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { root } from "../../scripts/run.mjs";
import { breakingErrors, checkAgainst } from "../breaking.mjs";

// Fixture JSON: hợp đồng do .NET sinh còn lại (content; catalog chuyển sang YAML spec-first ở #624).
const catalog = () => JSON.parse(readFileSync(join(root, "contracts", "openapi", "content.json"), "utf8"));
const withoutLastPath = () => {
  const s = catalog();
  delete s.paths[Object.keys(s.paths).pop()];
  return s;
};

test("ac212_2 xoá endpoint mà không tăng phiên bản bị báo phá vỡ", () => {
  const errors = breakingErrors(catalog(), withoutLastPath());
  assert.equal(errors.length, 1);
  assert.match(errors[0], /api-path-removed/);
});

test("ac212_2 xoá endpoint kèm tăng major info.version thì được phép", () => {
  const head = withoutLastPath();
  head.info.version = `${Number.parseInt(head.info.version, 10) + 1}.0.0`;
  assert.deepEqual(breakingErrors(catalog(), head), []);
});

test("ac212_2 thêm endpoint mới không phá vỡ", () => {
  const head = catalog();
  head.paths["/ac212-new"] = { get: { responses: { 200: { description: "OK" } } } };
  assert.deepEqual(breakingErrors(catalog(), head), []);
});

test("ac212_2 OpenAPI hiện tại không phá vỡ so với develop (hoặc đã tăng major)", () => {
  assert.deepEqual(checkAgainst(), {});
});

// Spec-first (CR #595): hợp đồng viết tay bằng YAML; lúc port, bản trên develop còn là JSON do .NET sinh.
const yamlSpec = (version, paths) =>
  `openapi: 3.1.1\ninfo:\n  title: sample\n  version: "${version}"\npaths:\n` +
  paths.map((p) => `  ${p}:\n    get:\n      responses:\n        "200":\n          description: OK\n`).join("");

test("#602 YAML xoá endpoint mà không tăng major bị báo phá vỡ, tăng major thì được", () => {
  const base = yamlSpec("1.0.0", ["/a", "/b"]);
  assert.match(breakingErrors(base, yamlSpec("1.1.0", ["/a"]))[0], /api-path-removed/);
  assert.deepEqual(breakingErrors(base, yamlSpec("2.0.0", ["/a"])), []);
});

test("#602 chuyển JSON (.NET) sang YAML viết tay vẫn so được phá vỡ", () => {
  const base = { openapi: "3.1.1", info: { title: "sample", version: "1.0.0" }, paths: {} };
  for (const path of ["/a", "/b"]) base.paths[path] = { get: { responses: { 200: { description: "OK" } } } };
  assert.deepEqual(breakingErrors(base, yamlSpec("1.0.0", ["/a", "/b"])), []);
  assert.match(breakingErrors(base, yamlSpec("1.0.0", ["/a"]))[0], /api-path-removed/);
});
