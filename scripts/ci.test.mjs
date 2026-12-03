// Kiểm workflow CI (spec §9.3, NFR #217, #539): mỗi PR chạy các nhóm test chuẩn + e2e song song trên ubuntu có Docker (Testcontainers), cache Go/pnpm.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { composeArgs } from "./dev.mjs";
import { root } from "./run.mjs";

const ci = readFileSync(join(root, ".github", "workflows", "ci.yml"), "utf8");

// Khối YAML của từng job (thụt 2 dấu cách dưới `jobs:`).
const jobs = Object.fromEntries(
  ci.slice(ci.indexOf("\njobs:\n")).split(/\n(?= {2}[\w-]+:\n)/).slice(1).map((b) => [b.match(/^ {2}([\w-]+):/)[1], `${b}\n`]),
);
const HEAVY = ["contracts", "frontend", "scripts", "e2e"];

test("ac217_1 CI chạy trên mọi PR: đủ nhóm test chuẩn (gồm Testcontainers) và e2e smoke trên ubuntu-latest", () => {
  assert.match(ci, /^on:\n(?: {2}.*\n)* {2}pull_request:/m);
  for (const job of HEAVY) {
    assert.ok(jobs[job], `thiếu job ${job}`);
    assert.match(jobs[job], /runs-on: ubuntu-latest/); // Docker có sẵn cho Testcontainers
    assert.ok(jobs[job].includes(`run: node scripts/test.mjs ${job}\n`), job);
    assert.match(jobs[job], /timeout-minutes: 15/);
  }
});

test("#598 job go chạy ma trận ubuntu/windows, ghim Go theo src/backend/go.mod, chạy nhóm go của test.mjs", () => {
  const go = jobs.go;
  assert.ok(go, "thiếu job go");
  assert.ok(go.includes("\n    needs: changes\n"));
  assert.ok(go.includes("\n    if: needs.changes.outputs.go == 'true'\n"));
  assert.ok(jobs.changes.includes("\n      go: ${{ steps.c.outputs.go }}"));
  assert.match(go, /os: \[ubuntu-latest, windows-latest\]/);
  assert.match(go, /runs-on: \$\{\{ matrix\.os \}\}/);
  assert.match(go, /fail-fast: false/);
  assert.match(go, /go-version-file: src\/backend\/go\.mod/);
  assert.match(go, /timeout-minutes: 15/);
  assert.ok(go.includes("run: node scripts/test.mjs go\n"));
});

test("#539 job nặng chạy song song: chỉ phụ thuộc job changes, không nối tiếp nhau", () => {
  for (const job of [...HEAVY, "images"]) assert.ok(jobs[job].includes("\n    needs: changes\n"), job);
  assert.doesNotMatch(jobs.changes, /needs:/);
});

test("#539 job nặng có if: theo output của job changes (scripts/check.mjs --ci), không dùng paths cấp workflow", () => {
  for (const job of [...HEAVY, "images"]) {
    assert.ok(jobs[job].includes(`\n    if: needs.changes.outputs.${job} == 'true'\n`), job);
    assert.ok(jobs.changes.includes(`\n      ${job}: \${{ steps.c.outputs.${job} }}`), job);
  }
  assert.match(jobs.changes, /node scripts\/check\.mjs --ci/);
  assert.match(jobs.changes, /fetch-depth: 0/);
  assert.doesNotMatch(ci, /paths(-ignore)?:/);
});

test("#539/#637 push main chạy đủ, push develop chỉ chạy job go (lưu cache Go ở nhánh mặc định); giữ concurrency và quyền tối thiểu", () => {
  assert.ok(ci.includes("\n  push:\n    branches: [main, develop]\n"));
  assert.ok(jobs.changes.includes('if [ "$REF" = refs/heads/develop ]; then echo go=true | tee -a "$GITHUB_OUTPUT"; exit 0; fi'));
  assert.ok(jobs.changes.includes("REF: ${{ github.ref }}"));
  assert.ok(ci.includes("concurrency:\n  group: ci-${{ github.ref }}\n  cancel-in-progress: true\n"));
  assert.ok(ci.includes("\npermissions:\n  contents: read\n"));
});

test("#539 test.mjs không tham số vẫn chạy đủ contracts/go/frontend/scripts", async () => {
  const { testSteps, groups } = await import("./test.mjs");
  assert.deepEqual(testSteps(), [...new Set([...groups.scripts, ...groups.contracts, ...groups.go, ...groups.frontend])]);
});

test("ac217_1 CI ghim toolchain theo repo và cache Go/pnpm, không còn .NET", () => {
  assert.match(ci, /go-version-file: src\/backend\/go\.mod/);
  assert.doesNotMatch(ci, /dotnet|nuget/i);
  assert.match(ci, /node-version-file: \.nvmrc/);
  const pnpm = JSON.parse(readFileSync(join(root, "src", "frontend", "package.json"), "utf8")).packageManager.split("@")[1];
  assert.match(ci, new RegExp(`version: ${pnpm.replaceAll(".", "\.")}`));
  assert.match(ci, /cache: pnpm/);
  assert.match(ci, /cache-dependency-path: src\/frontend\/pnpm-lock\.yaml/);
});

test("ac217_1 CI chạy smoke e2e trên stack Compose (sau khi build image) và cache trình duyệt Playwright", () => {
  const images = ci.slice(ci.indexOf("\n  images:"));
  assert.ok(images.indexOf("scripts/images.docker-test.mjs") < images.indexOf("run: node scripts/smoke.mjs"), "smoke sau build image");
  assert.match(images, /playwright install --with-deps chromium/);
  assert.equal(ci.match(/path: ~\/\.cache\/ms-playwright/g)?.length, 2);
});

test("#637/#641 job go và e2e: khôi phục cache Go theo go.sum (go test dùng lại kết quả gói không đổi); chỉ job go khi push develop lưu", () => {
  const key = "key: go-${{ runner.os }}-${{ hashFiles('src/backend/go.sum') }}-${{ github.run_id }}\n";
  for (const name of ["go", "e2e"]) {
    const job = jobs[name];
    assert.match(job, /cache: false/, name);
    assert.doesNotMatch(job, /cache-dependency-path: src\/backend/, name);
    assert.match(job, /go env GOCACHE/, name);
    assert.match(job, /go env GOMODCACHE/, name);
    assert.ok(job.includes(key), name);
    assert.ok(job.includes("restore-keys: |\n            go-${{ runner.os }}-${{ hashFiles('src/backend/go.sum') }}-\n"), name);
    assert.ok(job.indexOf("actions/cache/restore@") < job.indexOf("run: node scripts/test.mjs"), name);
    // Cache Go chỉ qua restore/save tách riêng (actions/cache@ vừa khôi phục vừa lưu ở mọi nhánh).
    for (const step of job.split(/\n(?=\s*- )/).filter((block) => block.includes("steps.goenv.outputs")))
      assert.doesNotMatch(step, /uses: actions\/cache@/, `${name}: cache Go không lưu ở PR`);
  }
  // Windows: cache Go trên ổ D: (giải nén trên C: chậm), đặt trước khi đọc go env.
  const windows = jobs.go.indexOf("- if: runner.os == 'Windows'");
  assert.ok(windows > 0 && windows < jobs.go.indexOf("- id: goenv"));
  assert.ok(jobs.go.includes("echo 'GOCACHE=D:\\go-build' >> \"$GITHUB_ENV\""));
  assert.ok(jobs.go.includes("echo 'GOMODCACHE=D:\\go-mod' >> \"$GITHUB_ENV\""));
  const save = jobs.go.indexOf("actions/cache/save@");
  assert.ok(save > jobs.go.indexOf("run: node scripts/test.mjs go"), "lưu sau khi test");
  assert.ok(jobs.go.slice(0, save).endsWith("- if: github.ref == 'refs/heads/develop'\n        uses: "), "chỉ develop lưu");
  assert.ok(jobs.go.slice(save).includes(key));
  assert.doesNotMatch(jobs.e2e, /actions\/cache\/save@/);
});

test("#641 cache build Next lưu một lần mỗi PR (key theo lockfile), job images chỉ đọc cache buildkit, setup-buildx không dọn builder", () => {
  assert.ok(jobs.e2e.includes("key: next-${{ runner.os }}-${{ hashFiles('src/frontend/pnpm-lock.yaml') }}\n"));
  assert.ok(jobs.images.includes("run: node scripts/images.mjs bake --tag ci --cache gha-read > docker-bake.json"));
  for (const [name, text] of workflows)
    for (const match of text.matchAll(/uses: docker\/setup-buildx-action@\S+.*\n((?: {8}.*\n)*)/g)) assert.match(match[1], /cleanup: false/, name);
});

test("#636 e2e trên CI: next build + next start (cache .next/cache), BFF binary, 4 worker song song, spec sửa stub localization chạy sau cùng", () => {
  assert.ok(jobs.e2e.includes("path: src/frontend/apps/*/.next/cache\n"));
  assert.ok(jobs.e2e.indexOf(".next/cache") < jobs.e2e.indexOf("run: node scripts/test.mjs e2e"));
  const config = readFileSync(join(root, "src", "frontend", "playwright.config.ts"), "utf8");
  assert.match(config, /`pnpm -C apps\/\$\{app\} build && .*exec next start -p \$\{port\}`/);
  // #521: fetch cache khôi phục từ lần chạy trước giữ dữ liệu BFF cũ → xoá trước next start.
  assert.match(config, /rmSync\('apps\/\$\{app\}\/\.next\/cache\/fetch-cache'/);
  assert.match(config, /CI \? `go build -o "\$\{output\}" \.\/bff\/\$\{app\}\/cmd\/bff-\$\{app\} && "\$\{output\}"`/);
  assert.match(config, /fullyParallel: true/);
  assert.match(config, /workers: CI \? 4 : undefined/);
  assert.match(config, /testMatch: "localization\.spec\.ts", dependencies: \["chromium"\]/);
  assert.match(config, /testIgnore: \["smoke\/\*\*", "localization\.spec\.ts"\]/);
});

test("#637 go test không tắt test cache (-count) nên dùng lại được kết quả gói không đổi", async () => {
  const { groups } = await import("./test.mjs");
  for (const step of groups.go) assert.ok(!step.args.some((arg) => arg.startsWith("-count")), step.args.join(" "));
});

const workflows = ["ci.yml", "deploy.yml", "omi-audit.yml"].map((name) => [name, readFileSync(join(root, ".github", "workflows", name), "utf8").replace(/\r\n/g, "\n")]);

test("ac217_1/#637 mọi workflow: action ghim theo commit SHA, mọi job có timeout-minutes; dependabot nâng github-actions", () => {
  for (const [name, text] of workflows) {
    const uses = [...text.matchAll(/uses: (\S+)/g)].map((m) => m[1]);
    assert.ok(uses.length > 0, name);
    for (const use of uses) assert.match(use, /@[0-9a-f]{40}$/, `${name}: ${use}`);
    for (const block of text.slice(text.indexOf("\njobs:\n")).split(/\n(?= {2}[\w-]+:\n)/).slice(1))
      assert.match(block, /\n {4}timeout-minutes: \d+\n/, `${name}: ${block.split("\n")[0]}`);
  }
  assert.match(readFileSync(join(root, ".github", "dependabot.yml"), "utf8"), /package-ecosystem: github-actions/);
});

test("#638 job images: bake song song mọi image (danh sách scripts/images.mjs, cache gha) trước test image và smoke", () => {
  const images = jobs.images;
  const bakeFile = images.indexOf("run: node scripts/images.mjs bake --tag ci --cache gha-read > docker-bake.json");
  const bake = images.indexOf("docker/bake-action@");
  assert.ok(images.indexOf("docker/setup-buildx-action@") < bakeFile && bakeFile < bake, "setup-buildx → sinh bake → bake-action");
  assert.match(images.slice(bake), /source: \.\n {10}files: docker-bake\.json\n {10}load: true\n/);
  assert.ok(bake < images.indexOf("run: node --test scripts/images.docker-test.mjs"));
  assert.match(images, /\n {4}env:\n {6}MINIBOX_IMAGES_BUILT: "1"/);
});

test("ac217_1 compose ci: image app (tag ci, build bằng scripts/images.mjs), chỉ admin, shop và Mailpit (smoke #514) mở cổng trên 127.0.0.1", () => {
  const c = JSON.parse(execFileSync("docker", [...composeArgs("ci"), "config", "--format", "json"], { cwd: root, encoding: "utf8", env: { ...process.env, MINIBOX_TAG: "ci" } }));
  assert.equal(c.name, "minibox-ci");
  for (const svc of ["backend-identity", "backend-localization", "backend-catalog", "backend-content", "bff-admin", "bff-shop", "frontend-admin", "frontend-shop"]) {
    assert.equal(c.services[svc].image, `ghcr.io/omi-home/minibox/${svc}:ci`, svc);
    assert.ok(c.services[svc].healthcheck?.test, `${svc} thiếu healthcheck`);
  }
  const published = Object.entries(c.services).filter(([, s]) => s.ports?.length).map(([n, s]) => [n, s.ports.map((p) => p.host_ip)]);
  assert.deepEqual(published, [["frontend-admin", ["127.0.0.1"]], ["frontend-shop", ["127.0.0.1"]], ["infra-mailpit", ["127.0.0.1"]]]);
});
