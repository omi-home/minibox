// Nguồn duy nhất của danh sách image app (CR #635, #638): suy từ thư mục, thêm service/BFF/app không sửa YAML hay test.
//   src/backend/services/<svc>/cmd/<svc> → backend-<svc>   (LIBVIPS=1 khi service có file `//go:build vips`)
//   src/backend/bff/<x>/cmd/bff-<x>      → bff-<x>
//   src/frontend/apps/<x>                → frontend-<x>
// Tag `ghcr.io/omi-home/minibox/<name>:<tag>` khớp image trong deploy/apps.yaml (compose ci dùng tag `ci`).
//   node scripts/images.mjs bake --tag <tag> [--cache gha|gha-read] > docker-bake.json   (deploy/CI: docker/bake-action đọc file)
//   node scripts/images.mjs build [--tag ci]                                   (máy dev: build mọi image từ mã hiện tại)
import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { isMain, root } from "./run.mjs";

export const REGISTRY = "ghcr.io/omi-home/minibox";
const backend = join(root, "src", "backend");
const directories = (path) => (existsSync(path) ? readdirSync(path, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((entry) => entry.name).sort() : []);
const goFiles = (path) =>
  readdirSync(path, { withFileTypes: true, recursive: true }).filter((entry) => entry.isFile() && entry.name.endsWith(".go")).map((entry) => join(entry.parentPath, entry.name));

/** Image app: { name, dockerfile, args } theo thứ tự backend, bff, frontend. */
export function images() {
  const services = directories(join(backend, "services"))
    .filter((service) => existsSync(join(backend, "services", service, "cmd", service)))
    .map((service) => {
      const usesVips = goFiles(join(backend, "services", service)).some((file) => /^\/\/go:build vips\b/m.test(readFileSync(file, "utf8")));
      return { name: `backend-${service}`, dockerfile: "src/backend/Dockerfile", args: { TARGET: `services/${service}/cmd/${service}`, ...(usesVips ? { LIBVIPS: "1" } : {}) } };
    });
  const bffs = directories(join(backend, "bff"))
    .filter((app) => existsSync(join(backend, "bff", app, "cmd", `bff-${app}`)))
    .map((app) => ({ name: `bff-${app}`, dockerfile: "src/backend/Dockerfile", args: { TARGET: `bff/${app}/cmd/bff-${app}` } }));
  const frontends = directories(join(root, "src", "frontend", "apps"))
    .filter((app) => existsSync(join(root, "src", "frontend", "apps", app, "package.json")))
    .map((app) => ({ name: `frontend-${app}`, dockerfile: "src/frontend/Dockerfile", args: { APP: app } }));
  return [...services, ...bffs, ...frontends];
}

export const imageTag = (name, tag) => `${REGISTRY}/${name}:${tag}`;

/**
 * Định nghĩa bake (JSON) build song song mọi image. cache "gha": đọc + ghi cache GitHub Actions riêng từng image (deploy trên
 * develop); "gha-read": chỉ đọc (PR: cache PR chỉ PR đó dùng được, ghi mode=max mỗi run làm vượt hạn mức 10 GB, #641).
 */
export function bakeDefinition({ tag, cache } = {}) {
  const target = Object.fromEntries(
    images().map(({ name, dockerfile, args }) => [
      name,
      {
        context: ".",
        dockerfile,
        args,
        tags: [imageTag(name, tag)],
        ...(cache?.startsWith("gha") ? { "cache-from": [`type=gha,scope=${name}`] } : {}),
        ...(cache === "gha" ? { "cache-to": [`type=gha,mode=max,scope=${name}`] } : {}),
      },
    ]),
  );
  return { group: { default: { targets: Object.keys(target) } }, target };
}

/**
 * Build (bake --load) mọi image tag `tag` từ mã hiện tại; layer không đổi lấy từ cache nên lần sau nhanh. Luôn build thay vì
 * chỉ build image thiếu: tag cũ trong Docker cục bộ có thể là bản build từ mã cũ. Job CI images đã build bằng bake-action
 * thì đặt MINIBOX_IMAGES_BUILT=1 để bỏ qua.
 */
export function ensureImages(tag = "ci") {
  if (process.env.MINIBOX_IMAGES_BUILT === "1") return;
  const file = join(mkdtempSync(join(tmpdir(), "minibox-bake-")), "docker-bake.json");
  writeFileSync(file, JSON.stringify(bakeDefinition({ tag })));
  execFileSync("docker", ["buildx", "bake", "-f", file, "--load"], { cwd: root, stdio: "inherit" });
}

if (isMain(import.meta.url)) {
  const [command, ...rest] = process.argv.slice(2);
  const option = (name) => (rest.includes(`--${name}`) ? rest[rest.indexOf(`--${name}`) + 1] : undefined);
  if (command === "bake") console.log(JSON.stringify(bakeDefinition({ tag: option("tag") ?? "ci", cache: option("cache") }), null, 2));
  else if (command === "build") ensureImages(option("tag") ?? "ci");
  else (console.error("Dùng: node scripts/images.mjs bake --tag <tag> [--cache gha] | build [--tag ci]"), process.exit(2));
}
