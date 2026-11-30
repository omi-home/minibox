// Khung backend Go (CR #595, #598): một module src/backend/go.mod và Dockerfile multi-stage chung cho mọi binary Go.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { backend } from "./run.mjs";

// Chuẩn hoá CRLF (checkout Windows) để regex neo ^…$ với cờ m vẫn khớp.
const read = (f) => readFileSync(join(backend, f), "utf8").replaceAll("\r\n", "\n");

test("#598 go.mod: một module cho src/backend, ghim phiên bản Go", () => {
  const mod = read("go.mod");
  assert.match(mod, /^module minibox$/m);
  assert.match(mod, /^go 1\.\d+(\.\d+)?$/m);
});

test("#598 go.Dockerfile: build tĩnh trên image golang ghim digest, runtime alpine ghim digest, user không phải root, health check", () => {
  const df = read("go.Dockerfile");
  const froms = [...df.matchAll(/^FROM (\S+)/gm)].map((m) => m[1]);
  assert.equal(froms.length, 2, "multi-stage: build + runtime");
  assert.match(froms[0], /^golang:[\d.]+-alpine@sha256:[0-9a-f]{64}$/);
  assert.match(froms[1], /^alpine:[\d.]+@sha256:[0-9a-f]{64}$/);
  // Phiên bản Go của image build khớp go.mod.
  assert.ok(froms[0].startsWith(`golang:${read("go.mod").match(/^go (\S+)$/m)[1]}`), froms[0]);
  assert.match(df, /^ARG TARGET$/m);
  assert.match(df, /go build .*-trimpath/);
  assert.match(df, /COPY database\/schemas/); // --migrate nhúng script bằng embed.FS
  // go.mod replace minibox/database/schemas => ../../database/schemas: thư mục phải có trước go mod download.
  assert.ok(df.search(/^COPY database\/schemas/m) < df.search(/^RUN go mod download/m), "COPY database/schemas trước go mod download");
  assert.match(df, /^USER \d+:\d+$/m);
  assert.doesNotMatch(df, /^USER 0/m);
  assert.match(df, /HEALTHCHECK .*\/health\/ready/);
  assert.match(df, /apk add --no-cache .*tzdata/);
});
