// Khung backend Go (CR #595, #598): một module src/backend/go.mod và Dockerfile multi-stage chung cho mọi binary Go.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { backend, root } from "./run.mjs";

// Chuẩn hoá CRLF (checkout Windows) để regex neo ^…$ với cờ m vẫn khớp.
const read = (f) => readFileSync(join(backend, f), "utf8").replaceAll("\r\n", "\n");

test("ac174_1 repo có khung theo spec §8.1, root không chứa file của frontend/backend", () => {
  for (const path of ["src/backend/go.mod", "src/backend/pkg", "src/backend/services", "src/backend/templates/service",
    "src/frontend/package.json", "src/frontend/pnpm-workspace.yaml", "src/frontend/pnpm-lock.yaml", "contracts/openapi", "database", "docs"]) {
    assert.ok(existsSync(join(root, path)), `thiếu ${path}`);
  }
  for (const path of ["package.json", "pnpm-lock.yaml", "pnpm-workspace.yaml", "node_modules", "go.mod", "frontend", "backend"]) {
    assert.ok(!existsSync(join(root, path)), `root không được có ${path}`);
  }
});

test("#610 không còn mã hay cấu hình .NET trong repo", () => {
  const files = execFileSync("git", ["ls-files"], { cwd: root, encoding: "utf8" }).split("\n");
  const dotnet = files.filter((f) => /\.(cs|csproj|sln|slnx|props|targets)$|(^|\/)(global\.json|NuGet\.config)$/i.test(f));
  assert.deepEqual(dotnet, []);
});

test("#648 comment trong src/backend không còn tên kiểu/thư mục của bản .NET đã gỡ; nhắc .NET chỉ ở chỗ tương thích dữ liệu", () => {
  const grep = (pattern) => {
    try {
      return execFileSync("git", ["grep", "-nE", pattern, "--", "."], { cwd: backend, encoding: "utf8" }).split("\n").filter(Boolean);
    } catch (error) {
      if (error.status === 1) return []; // git grep thoát 1 khi không khớp; lỗi khác (không phải repo…) phải làm test fail
      throw error;
    }
  };
  // Tên kiểu/gói .NET và thư mục đã gỡ (database/templates, database/schemas ở gốc repo) không còn nơi nào nhắc.
  assert.deepEqual(grep("BuildingBlocks|EfUnitOfWork|NpgsqlUnitOfWork|PostgresIdempotencyStore|EfRepository|EF Core|DbContext|ApiHostTests|AddLocaleReplica|Directory\\.Build|NuGet|(^|[^/])database/(templates|schemas)/"), []);
  // ".NET" chỉ còn ở ràng buộc tương thích dữ liệu đã lưu và migration gỡ bảng wolverine_* (thông báo xả outbox/inbox cũ).
  const allowed = [/^pkg\/migrate\//, /^services\/identity\/internal\/integrations\/security\/(secret\.go|security_test\.go)$/,
    /^services\/identity\/internal\/domain\/account\.go$/, /^services\/catalog\/internal\/store\/product_repository\.go$/,
    /^services\/[a-z]+\/database\/scripts\/migrations\/\d{4}_(outbox-inbox|drop-wolverine)\.sql$/];
  assert.deepEqual(grep("\\.NET\\b").filter((line) => !allowed.some((pattern) => pattern.test(line.split(":")[0]))), []);
});

test("ac455_4 mã Go không ghép chuỗi vào SQL (fmt.Sprintf/+ quanh câu SQL; chỉ query có tham số)", () => {
  const files = execFileSync("git", ["ls-files", "*.go"], { cwd: backend, encoding: "utf8" }).split("\n")
    // internal/pgtest chỉ dùng trong test (dựng DB tạm với mật khẩu cố định).
    .filter((f) => f && !f.endsWith("_test.go") && !f.endsWith(".gen.go") && !f.startsWith("internal/pgtest/"));
  const sqlKeyword = /\b(SELECT|INSERT|UPDATE|DELETE|WHERE)\b/;
  const hits = files.flatMap((f) =>
    read(f).split("\n").flatMap((line, i) =>
      sqlKeyword.test(line) && (/fmt\.Sprintf\(/.test(line) || /"\s*\+\s*\w|\w\s*\+\s*"/.test(line)) ? [`${f}:${i + 1}`] : []),
  );
  assert.deepEqual(hits, []);
});

test("#598 go.mod: một module cho src/backend, ghim phiên bản Go", () => {
  const mod = read("go.mod");
  assert.match(mod, /^module minibox$/m);
  assert.match(mod, /^go 1\.\d+(\.\d+)?$/m);
});

test("#598 Dockerfile: build tĩnh trên image golang ghim digest, runtime alpine ghim digest, user không phải root, health check", () => {
  const df = read("Dockerfile");
  const froms = [...df.matchAll(/^FROM (\S+)/gm)].map((m) => m[1]);
  assert.equal(froms.length, 2, "multi-stage: build + runtime");
  assert.match(froms[0], /^golang:[\d.]+-alpine@sha256:[0-9a-f]{64}$/);
  assert.match(froms[1], /^alpine:[\d.]+@sha256:[0-9a-f]{64}$/);
  // Phiên bản Go của image build khớp go.mod.
  assert.ok(froms[0].startsWith(`golang:${read("go.mod").match(/^go (\S+)$/m)[1]}`), froms[0]);
  assert.match(df, /^ARG TARGET$/m);
  assert.match(df, /go build .*-trimpath/);
  // #632: migration nằm trong services/<svc>/database (cùng module), không COPY gì ngoài src/backend.
  assert.doesNotMatch(df, /^COPY database/m);
  assert.doesNotMatch(read("go.mod"), /minibox\/database/);
  assert.match(df, /^USER \d+:\d+$/m);
  assert.doesNotMatch(df, /^USER 0/m);
  assert.match(df, /HEALTHCHECK .*\/health\/ready/);
  assert.match(df, /apk add --no-cache .*tzdata/);
});

test("#638 Dockerfile Go: go build/go test qua cache mount go-build (image build cùng lúc dùng lại gói đã biên dịch)", () => {
  const df = read("Dockerfile");
  const build = df.slice(df.indexOf("RUN --mount=type=cache,target=/root/.cache/go-build "));
  assert.ok(build.length < df.length, "thiếu cache mount go-build");
  assert.match(build.split("\n\n")[0], /go build/);
  assert.match(build.split("\n\n")[0], /go test -tags vips/);
});
