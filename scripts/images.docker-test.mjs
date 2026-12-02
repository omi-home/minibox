// Kiểm nội dung image app (src/backend/Dockerfile, src/frontend/Dockerfile). Cần Docker; chạy ở job CI `images`
// (node --test scripts/images.docker-test.mjs) sau khi bake-action đã build mọi image tag `ci`; máy dev thì build trước (#638).
// Danh sách image lấy từ scripts/images.mjs: thêm service/BFF/app tự có test, không sửa file này.
import { before, test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { ensureImages, imageTag, images } from "./images.mjs";
import { root } from "./run.mjs";

const docker = (args) => execFileSync("docker", args, { cwd: root, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], maxBuffer: 64 << 20 });
const inImage = (image, script) => docker(["run", "--rm", "--entrypoint", "sh", image, "-c", script]).trim();
const startWithoutConfig = (image) => {
  try {
    docker(["run", "--rm", image]);
    return "";
  } catch (error) {
    return `${error.stdout}${error.stderr}`;
  }
};

before(() => ensureImages("ci"));

for (const { name, dockerfile, args } of images().filter((image) => image.dockerfile === "src/backend/Dockerfile")) {
  test(`#604 #606 #607 image Go ${name}: user không phải root, chỉ có binary, health check, thiếu cấu hình thì dừng`, () => {
    const image = imageTag(name, "ci");
    assert.notEqual(inImage(image, "id -u"), "0");
    assert.equal(inImage(image, "ls /app"), "app");
    assert.match(docker(["image", "inspect", "-f", "{{json .Config.Healthcheck}}", image]), /health\/ready/);
    assert.match(startWithoutConfig(image), /thiếu cấu hình [A-Z_]+/);
    // content (#625): binary CGO với libvips nạp đủ thư viện.
    if (args.LIBVIPS) assert.doesNotMatch(inImage(image, "ldd /app/app 2>&1"), /not found|Error/i, dockerfile);
  });
}

for (const { name, args } of images().filter((image) => image.dockerfile === "src/frontend/Dockerfile")) {
  test(`ac220_1 image ${name}: standalone, user không phải root, không devDependencies/packages/config`, () => {
    const image = imageTag(name, "ci");
    assert.notEqual(inImage(image, "id -u"), "0");
    assert.equal(inImage(image, `test -f apps/${args.APP}/server.js && echo ok`), "ok");
    assert.equal(inImage(image, "find /app -path '*packages/config*' | head -1"), "");
    assert.equal(inImage(image, "ls node_modules/.pnpm 2>/dev/null | grep -E '^(eslint|typescript|vitest|@playwright)@' | head -1"), "");
  });
}
