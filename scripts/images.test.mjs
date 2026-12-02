// scripts/images.mjs (#638): một nguồn danh sách image cho CI (bake), deploy.yml, compose ci, smoke và test image.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { composeArgs } from "./dev.mjs";
import { bakeDefinition, images, REGISTRY } from "./images.mjs";
import { root } from "./run.mjs";

const backend = join(root, "src", "backend");
const directories = (path) => readdirSync(path, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((entry) => entry.name);

test("#638 danh sách image khớp thư mục services/*/cmd, bff/*/cmd, apps/* (thêm service không sửa YAML/test)", () => {
  const expected = [
    ...directories(join(backend, "services")).filter((service) => existsSync(join(backend, "services", service, "cmd", service))).map((service) => `backend-${service}`),
    ...directories(join(backend, "bff")).filter((app) => existsSync(join(backend, "bff", app, "cmd", `bff-${app}`))).map((app) => `bff-${app}`),
    ...directories(join(root, "src", "frontend", "apps")).filter((app) => existsSync(join(root, "src", "frontend", "apps", app, "package.json"))).map((app) => `frontend-${app}`),
  ].sort();
  const list = images();
  assert.deepEqual(list.map(({ name }) => name).sort(), expected);
  for (const { name, dockerfile, args } of list) {
    if (name.startsWith("frontend-")) {
      assert.equal(dockerfile, "src/frontend/Dockerfile", name);
      assert.ok(existsSync(join(root, "src", "frontend", "apps", args.APP)), name);
    } else {
      assert.equal(dockerfile, "src/backend/Dockerfile", name);
      assert.ok(existsSync(join(backend, args.TARGET)), name);
    }
  }
});

test("#638 LIBVIPS chỉ bật cho service có file //go:build vips (content)", () => {
  const vips = images().filter(({ args }) => args.LIBVIPS).map(({ name }) => name);
  assert.deepEqual(vips, ["backend-content"]);
});

test("#638 bake: mọi image trong nhóm default, tag ghcr theo tag truyền vào, cache gha riêng từng image", () => {
  const definition = bakeDefinition({ tag: "abc123", cache: "gha" });
  assert.deepEqual(definition.group.default.targets, images().map(({ name }) => name));
  for (const { name, dockerfile, args } of images()) {
    const target = definition.target[name];
    assert.deepEqual(target.tags, [`${REGISTRY}/${name}:abc123`]);
    assert.equal(target.context, ".");
    assert.equal(target.dockerfile, dockerfile);
    assert.deepEqual(target.args, args);
    assert.deepEqual(target["cache-from"], [`type=gha,scope=${name}`]);
    assert.deepEqual(target["cache-to"], [`type=gha,mode=max,scope=${name}`]);
  }
  assert.equal(bakeDefinition({ tag: "ci" }).target["bff-shop"]["cache-from"], undefined);
  // #641: PR chỉ đọc cache develop, không ghi.
  const readOnly = bakeDefinition({ tag: "ci", cache: "gha-read" }).target["bff-shop"];
  assert.deepEqual(readOnly["cache-from"], ["type=gha,scope=bff-shop"]);
  assert.equal(readOnly["cache-to"], undefined);
});

test("#638 tag image khớp deploy/apps.yaml; compose ci không build, dùng image tag MINIBOX_TAG", () => {
  const apps = readFileSync(join(root, "deploy", "apps.yaml"), "utf8");
  for (const { name } of images()) assert.ok(apps.includes(`image: ${REGISTRY}/${name}:\${MINIBOX_TAG:-latest}`), name);
  const config = JSON.parse(execFileSync("docker", [...composeArgs("ci"), "config", "--format", "json"], { cwd: root, encoding: "utf8", env: { ...process.env, MINIBOX_TAG: "ci" } }));
  for (const { name } of images()) {
    assert.equal(config.services[name]?.build, undefined, name);
    assert.equal(config.services[name]?.image, `${REGISTRY}/${name}:ci`, name);
  }
});
