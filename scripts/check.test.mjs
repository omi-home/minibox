// scripts/check.mjs (#539): chọn nhóm test theo file đổi so với origin/develop; dùng chung cho `check` và job `changes` của CI.
import { test } from "node:test";
import assert from "node:assert/strict";
import { ciOutputs, checkSteps, select } from "./check.mjs";
import { groups, testSteps } from "./test.mjs";

const cmds = (steps) => steps.map((s) => [s.cmd, ...s.args].join(" "));

test("#539 chỉ docs/*.md/ISSUE_TEMPLATE → không chạy gì, CI bỏ qua mọi job nặng", () => {
  const sel = select(["docs/technical-spec.md", "README.md", "src/frontend/README.md", ".github/ISSUE_TEMPLATE/bug.yml"]);
  assert.deepEqual(checkSteps(sel), []);
  assert.deepEqual(ciOutputs(sel), { contracts: false, go: false, frontend: false, scripts: false, e2e: false, images: false });
});

test("#539 sửa một service backend (Go) → go vet + go test, không dotnet", () => {
  for (const file of ["src/backend/services/content/internal/app/command/media.go", "src/backend/services/content/internal/store/queries/media.sql"]) {
    const all = cmds(checkSteps(select([file])));
    assert.ok(all.includes("go test ./..."), all.join("\n"));
    assert.ok(!all.some((c) => c.startsWith("dotnet") || /pnpm (lint|typecheck|test|build)$/.test(c)), all.join("\n"));
  }
});

test("#610 mọi file src/backend (sqlc.yaml, template, tools) → go vet + go test, không còn bước dotnet", () => {
  for (const f of ["src/backend/services/catalog/sqlc.yaml", "src/backend/templates/service/database/tables/sample.sql", "src/backend/tools/archtest/archtest.go"]) {
    const all = cmds(checkSteps(select([f])));
    assert.ok(all.includes("go test ./..."), `${f}: ${all.join(" | ")}`);
  }
  assert.ok(!cmds(testSteps()).some((c) => c.startsWith("dotnet")));
});

test("#539 #632 migration services/<svc>/database → go test (migration nhúng vào binary) + database/tests", () => {
  const sel = select(["src/backend/services/content/database/scripts/migrations/0005_drop-wolverine.sql"]);
  const all = cmds(checkSteps(sel));
  assert.ok(all.includes("go test ./..."), all.join(" | "));
  assert.ok(!all.some((c) => c.startsWith("dotnet")), all.join(" | "));
  assert.ok(all.some((c) => c.startsWith("node --test") && c.includes("database/tests/seed.test.mjs")));
  assert.equal(ciOutputs(sel).go, true);
  assert.equal(ciOutputs(sel).scripts, true);
});

test("#539 frontend đổi → pnpm install/lint/typecheck/test, không dotnet; CI chạy frontend + e2e + images", () => {
  const sel = select(["src/frontend/apps/admin/src/app/(dashboard)/page.tsx"]);
  assert.deepEqual(cmds(checkSteps(sel)), ["pnpm install --frozen-lockfile", "pnpm lint", "pnpm typecheck", "pnpm test"]);
  assert.deepEqual(ciOutputs(sel), { contracts: false, go: false, frontend: true, scripts: false, e2e: true, images: true });
});

test("#539 script đổi → chỉ node --test các test file nhắc tới nó", () => {
  const all = cmds(checkSteps(select(["scripts/accept.mjs"])));
  assert.equal(all.length, 1);
  assert.match(all[0], /^node --test .*scripts\/scripts\.test\.mjs/);
  assert.doesNotMatch(all[0], /ci\.test|database\/tests/);
  // workflow CI được ci.test.mjs đọc
  const wf = select([".github/workflows/ci.yml"]);
  assert.match(cmds(checkSteps(wf))[0], /scripts\/ci\.test\.mjs/);
  assert.ok(Object.values(ciOutputs(wf)).every(Boolean), "sửa workflow → CI chạy đủ job");
  // chính file test
  assert.deepEqual(cmds(checkSteps(select(["scripts/check.test.mjs"]))), ["node --test scripts/check.test.mjs"]);
});

test("#539 deploy/** → test compose (qua dev.mjs) và CI chạy images", () => {
  const sel = select(["deploy/ci/compose.yaml"]);
  assert.match(cmds(checkSteps(sel))[0], /scripts\/compose\.test\.mjs.*scripts\/ci\.test\.mjs|scripts\/ci\.test\.mjs.*scripts\/compose\.test\.mjs/);
  assert.deepEqual(ciOutputs(sel), { contracts: false, go: false, frontend: false, scripts: true, e2e: false, images: true });
});

test("#539 hợp đồng/client TS đổi → pnpm install + test hợp đồng + go (codegencheck)", () => {
  const sel = select(["contracts/openapi/content.yaml"]);
  assert.deepEqual(cmds(checkSteps(sel)), [
    "pnpm install --frozen-lockfile",
    "node --test contracts/tests/*.test.mjs",
    "go vet ./...",
    "go test ./...",
  ]);
  assert.equal(ciOutputs(sel).contracts, true);
  assert.equal(ciOutputs(sel).go, true, "tools/codegencheck kiểm spec sinh được Go");
  assert.equal(select(["contracts/events/identity.AccountRegistered.v1.json"]).go, false);
});

test("#539 file không phân loại được → chạy toàn bộ như scripts/test.mjs", () => {
  const sel = select([".nvmrc"]);
  assert.deepEqual(cmds(checkSteps(sel)), cmds(testSteps()));
  assert.deepEqual(ciOutputs(sel), { contracts: true, go: true, frontend: true, scripts: true, e2e: true, images: true });
});

test("#539 test.mjs: không tham số = đủ nhóm scripts/contracts/go/frontend; có tham số = đúng nhóm", () => {
  assert.deepEqual(cmds(testSteps()), [
    "node --test scripts/*.test.mjs database/tests/*.test.mjs",
    "pnpm install --frozen-lockfile",
    "node --test contracts/tests/*.test.mjs",
    "go vet ./...",
    "go test ./...",
    "pnpm lint",
    "pnpm typecheck",
    "pnpm test",
    "pnpm build",
  ]);
  assert.deepEqual(cmds(testSteps(["e2e"])), ["pnpm install --frozen-lockfile", "node scripts/e2e.mjs"]);
  assert.deepEqual(Object.keys(groups).sort(), ["contracts", "e2e", "frontend", "go", "scripts"]);
  assert.deepEqual(cmds(testSteps(["go"])), ["go vet ./...", "go test ./..."]);
  assert.throws(() => testSteps(["nope"]), /nope/);
});

test("#598 file Go → go vet + go test cả module, không dotnet; CI chạy job go", () => {
  for (const f of ["src/backend/services/identity/internal/app/command/login.go", "src/backend/go.mod", "src/backend/pkg/money/money_test.go"]) {
    const sel = select([f]);
    const all = cmds(checkSteps(sel));
    assert.ok(all.includes("go vet ./...") && all.includes("go test ./..."), `${f}: ${all.join(" | ")}`);
    assert.ok(!all.some((c) => c.startsWith("dotnet")), `${f}: ${all.join(" | ")}`);
    assert.deepEqual(ciOutputs(sel), { contracts: false, go: true, frontend: false, scripts: f.endsWith("go.mod"), e2e: false, images: true }, f); // image Go build từ cả module (#604)
  }
});

test("#638 danh sách image, smoke, test image → CI chạy job images (cần build image)", () => {
  for (const f of ["scripts/images.mjs", "scripts/images.docker-test.mjs", "scripts/smoke.mjs"]) assert.equal(ciOutputs(select([f])).images, true, f);
  assert.equal(ciOutputs(select(["scripts/run.mjs"])).images, false);
});

test("#598 Dockerfile → test tĩnh của Dockerfile Go, CI chạy job go", () => {
  const sel = select(["src/backend/Dockerfile"]);
  assert.ok(cmds(checkSteps(sel)).some((c) => c.startsWith("node --test") && c.includes("scripts/backend-go.test.mjs")));
  assert.equal(ciOutputs(sel).go, true);
});

test("#604 service Go (localization): file trong service hoặc migration của nó → go vet + go test, không dotnet; CI build lại image", () => {
  for (const f of ["src/backend/services/localization/internal/store/queries/locale.sql", "src/backend/services/localization/database/scripts/migrations/0099_x.sql"]) {
    const sel = select([f]);
    const all = cmds(checkSteps(sel));
    assert.ok(all.includes("go vet ./..."), f);
    assert.ok(!all.some((c) => c.startsWith("dotnet")), f);
    assert.equal(ciOutputs(sel).go, true, f);
    assert.equal(ciOutputs(sel).images, true, f);
  }
});

test("#606 BFF Go (bff-admin): file trong bff/ (kể cả oapi-codegen.yaml) → go vet + go test, không dotnet; CI chạy go + e2e + images", () => {
  for (const f of ["src/backend/bff/admin/internal/api/server.go", "src/backend/bff/admin/internal/api/gen/oapi-codegen.yaml"]) {
    const sel = select([f]);
    const all = cmds(checkSteps(sel));
    assert.ok(all.includes("go vet ./...") && all.includes("go test ./..."), `${f}: ${all.join(" | ")}`);
    assert.ok(!all.some((c) => c.startsWith("dotnet")), `${f}: ${all.join(" | ")}`);
    assert.deepEqual(ciOutputs(sel), { contracts: false, go: true, frontend: false, scripts: false, e2e: true, images: true }, f);
  }
});
