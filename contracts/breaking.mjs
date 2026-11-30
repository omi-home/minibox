// Kiểm thay đổi phá vỡ OpenAPI so với develop bằng oasdiff (spec §6.3, D17). Phá vỡ chỉ được phép khi tăng major của info.version.
// Chạy: node contracts/breaking.mjs [ref]   (mặc định origin/develop, hoặc env OPENAPI_BASE_REF). Cần Docker.
import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { isMain, root } from "../scripts/run.mjs";

export const OASDIFF_IMAGE = "tufin/oasdiff:v1.41.0";
// Spec YAML (spec-first, CR #595) đọc major bằng regex trong khối `info:` để không cần thư viện YAML ở root.
// ponytail: chỉ hiểu `version:` thụt lề dưới `info:` ở cột 0; đủ cho spec viết tay theo mẫu.
const yamlVersion = /^info:[ \t]*\r?\n(?:[ \t]+.*\r?\n)*?[ \t]+version:[ \t]*["']?(\d+)/m;
const major = (spec) =>
  Number.parseInt(typeof spec === "string" ? (yamlVersion.exec(spec)?.[1] ?? "0") : String(spec?.info?.version ?? "0"), 10) || 0;
const specFile = (name, spec) => (typeof spec === "string" ? [`${name}.yaml`, spec] : [`${name}.json`, JSON.stringify(spec)]);

/** So hai spec (object JSON, hoặc chuỗi YAML). Trả danh sách lỗi: rỗng khi không phá vỡ hoặc đã tăng major. */
export function breakingErrors(base, head) {
  if (major(head) > major(base)) return [];
  const dir = mkdtempSync(join(tmpdir(), "oasdiff-"));
  try {
    const [baseFile, baseText] = specFile("base", base);
    const [headFile, headText] = specFile("head", head);
    writeFileSync(join(dir, baseFile), baseText);
    writeFileSync(join(dir, headFile), headText);
    const r = spawnSync(
      "docker",
      ["run", "--rm", "-v", `${dir}:/w:ro`, OASDIFF_IMAGE, "breaking", `/w/${baseFile}`, `/w/${headFile}`, "--fail-on", "ERR"],
      { encoding: "utf8" },
    );
    if (r.status === 0) return [];
    if (r.status === 1 && /\berror\b/.test(r.stdout)) return [r.stdout.trim()];
    throw new Error(`oasdiff lỗi (exit ${r.status}): ${r.error?.message ?? ""}${r.stderr}`);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const git = (...args) => execFileSync("git", args, { cwd: root, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });

/** Đảm bảo ref có trong repo (CI checkout nông chưa có origin/develop). */
function ensureRef(ref) {
  try {
    git("rev-parse", "--verify", "--quiet", `${ref}^{commit}`);
  } catch {
    const m = /^origin\/(.+)$/.exec(ref);
    if (!m) throw new Error(`Không thấy ref ${ref}`);
    git("fetch", "--depth=1", "origin", `${m[1]}:refs/remotes/${ref}`);
  }
}

const readSpec = (file, text) => (file.endsWith(".json") ? JSON.parse(text) : text);

/** Bản spec của service trên ref: cùng tên file, hoặc đuôi kia (.json do .NET sinh → .yaml viết tay khi port sang Go). */
function baseSpec(ref, file) {
  const name = file.replace(/\.(json|yaml)$/, "");
  for (const candidate of [file, `${name}.json`, `${name}.yaml`]) {
    try {
      return readSpec(candidate, git("show", `${ref}:contracts/openapi/${candidate}`));
    } catch {
      // thử tên kế
    }
  }
  return null; // service mới
}

/** Kiểm mọi contracts/openapi/*.{json,yaml} so với ref. Service chưa có trên ref thì bỏ qua. Trả { file: lỗi[] } chỉ gồm file phá vỡ. */
export function checkAgainst(ref = process.env.OPENAPI_BASE_REF || "origin/develop") {
  ensureRef(ref);
  const failures = {};
  for (const file of readdirSync(join(root, "contracts", "openapi")).filter((f) => /\.(json|yaml)$/.test(f))) {
    const base = baseSpec(ref, file);
    if (base === null) continue;
    const errors = breakingErrors(base, readSpec(file, readFileSync(join(root, "contracts", "openapi", file), "utf8")));
    if (errors.length) failures[file] = errors;
  }
  return failures;
}

if (isMain(import.meta.url)) {
  const failures = checkAgainst(process.argv[2]);
  for (const [file, errors] of Object.entries(failures)) console.error(`${file}: thay đổi phá vỡ mà chưa tăng major info.version\n${errors.join("\n")}`);
  process.exit(Object.keys(failures).length ? 1 : 0);
}
