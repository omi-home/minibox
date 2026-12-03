// Sinh lại ảnh chuẩn e2e/design.spec.ts (8 ảnh /design × 4 breakpoint) trên Linux như CI, trong container Playwright cùng phiên bản
// @playwright/test. Chạy sau mọi thay đổi giao diện có chủ đích ở packages/ui hoặc /design, rồi commit ảnh mới (#572).
// Cần Docker. Mã nguồn chép vào container (không dùng node_modules Windows/macOS của máy), chỉ thư mục ảnh chuẩn được ghi ra.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { frontend } from "./run.mjs";

const pkg = JSON.parse(readFileSync(join(frontend, "package.json"), "utf8"));
const version = pkg.devDependencies["@playwright/test"];
const snapshots = join(frontend, "e2e", "design.spec.ts-snapshots");
const sh = [
  "mkdir -p /work && cd /src && tar --exclude=node_modules --exclude=.next --exclude=test-results -cf - . | tar -xf - -C /work",
  `cd /work && npm install -g --silent ${pkg.packageManager} && CI=1 pnpm install --frozen-lockfile`,
  // =all: ghi lại cả ảnh còn lệch dưới ngưỡng 1% (mặc định chỉ ghi ảnh fail, ảnh cũ dần lệch tích lũy).
  "CI=1 E2E_DESIGN_ONLY=1 pnpm exec playwright test e2e/design.spec.ts -g ac231_3 --update-snapshots=all",
  "cp e2e/design.spec.ts-snapshots/*.png /out/",
].join(" && ");
const r = spawnSync("docker", ["run", "--rm", "--ipc=host", "-v", `${frontend}:/src:ro`, "-v", `${snapshots}:/out`,
  `mcr.microsoft.com/playwright:v${version}-noble`, "bash", "-c", sh], { stdio: "inherit" });
process.exit(r.status ?? 1);
