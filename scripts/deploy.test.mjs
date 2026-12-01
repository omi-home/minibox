// Compose staging/production + Caddy chung (spec §8.2, §8.4). Cần Docker (docker compose config, caddy validate).
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { composeArgs } from "./dev.mjs";
import { root } from "./run.mjs";

const run = (cmd, args) => execFileSync(cmd, args, { cwd: root, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });
const config = (env) => JSON.parse(run("docker", [...composeArgs(env), "config", "--format", "json"]));
const caddyArgs = ["compose", "-f", join("deploy", "caddy", "compose.yaml"), "--env-file", join("deploy", "caddy", ".env.example")];
const ENVS = ["staging", "production"];

for (const env of ENVS) {
  test(`ac220_4 ${env}: secret mount từ /srv/minibox/${env}/secrets/, không có mật khẩu dạng biến môi trường`, () => {
    const c = config(env);
    assert.equal(c.name, `minibox-${env}`);
    const secrets = Object.values(c.secrets ?? {});
    assert.ok(secrets.length >= 3);
    for (const s of secrets) assert.match(s.file.replaceAll("\\", "/"), new RegExp(`^(\\w:)?/srv/minibox/${env}/secrets/[^/]+$`));
    for (const [name, s] of Object.entries(c.services)) {
      assert.equal(s.container_name, `minibox-${env}-${name}`);
      for (const key of Object.keys(s.environment ?? {}))
        assert.ok(!/PASS(WORD)?$/.test(key), `${name}: ${key} phải đọc từ Docker secret (*_FILE)`);
    }
    assert.equal(c.services["database-postgres"].environment.POSTGRES_PASSWORD_FILE, "/run/secrets/postgres_admin");
  });

  test(`ac220_1 ${env}: service app từ image theo MINIBOX_TAG; frontend và BFF trên mạng edge, backend thì không; health check`, () => {
    const c = config(env);
    const apps = ["backend-identity", "backend-localization", "backend-catalog", "backend-content", "bff-admin", "bff-shop", "frontend-admin", "frontend-shop"];
    for (const name of apps) {
      const s = c.services[name];
      assert.ok(s, `thiếu ${name}`);
      assert.match(s.image, new RegExp(`^ghcr\.io/omi-home/minibox/${name}:`));
      assert.equal(s.build, undefined, `${name} không build trên homeserver`);
      assert.equal(s.restart, "unless-stopped");
      assert.ok(s.healthcheck?.test?.join(" ").includes(name.startsWith("frontend-") ? ":3000/" : ":8080/health/ready"), `${name} healthcheck`);
      const nets = Object.keys(s.networks ?? {});
      assert.equal(nets.includes("edge"), !name.startsWith("backend-"), `${name}: ${nets}`);
      if (name.startsWith("backend-")) assert.ok(nets.includes("otel"), `${name} gửi OTLP qua mạng otel`);
    }
    assert.ok(Object.keys(c.services["backend-identity"].secrets.reduce((o, x) => ({ ...o, [x.target]: 1 }), {})).includes("MFA_ENCRYPTION_KEY"));
    assert.deepEqual(c.services["backend-localization"].secrets.map((x) => x.target).sort(), ["DATABASE_URL", "RABBITMQ_URL"]); // binary Go (#604)
    // catalog/content thêm access key S3 của riêng nó (#494, spec §7.1); catalog là binary Go (#624).
    assert.deepEqual(c.services["backend-catalog"].secrets.map((x) => x.target).sort(),
      ["DATABASE_URL", "RABBITMQ_URL", "STORAGE_ACCESS_KEY", "STORAGE_SECRET_KEY"]);
    assert.deepEqual(c.services["backend-content"].secrets.map((x) => x.target).sort(),
      ["ConnectionStrings__App", "ConnectionStrings__RabbitMq", "Storage__AccessKey", "Storage__SecretKey"]);
    // #606: phiên admin do bff-admin (Go) giữ; Next admin chỉ còn UI, không secret.
    assert.deepEqual(c.services["bff-admin"].secrets.map((x) => x.target), ["ADMIN_SESSION_KEY"]);
    assert.equal(c.services["frontend-admin"].secrets, undefined);
    // #607: phiên khách do bff-shop (Go) giữ; Next shop chỉ còn UI, không secret.
    assert.deepEqual(c.services["bff-shop"].secrets.map((x) => x.target), ["SHOP_SESSION_KEY"]);
    assert.equal(c.services["frontend-shop"].secrets, undefined);
  });

  test(`ac220_4 ${env}: container runtime không nhận chuỗi migrator hay bí mật dạng biến môi trường (173.37)`, () => {
    for (const [name, s] of Object.entries(config(env).services)) {
      const keys = Object.keys(s.environment ?? {});
      assert.ok(!keys.includes("MINIBOX_MIGRATOR_CONNECTION"), `${name} có MINIBOX_MIGRATOR_CONNECTION`);
      for (const key of keys) assert.doesNotMatch(key, /^ConnectionStrings__|EncryptionKey|SESSION_KEY|RABBITMQ_URL/, `${name}: ${key} phải là Docker secret`);
    }
  });

  test(`ac220_4 ${env}: không dịch vụ nào publish cổng (chỉ Caddy chung ra ngoài)`, () => {
    for (const [name, s] of Object.entries(config(env).services)) assert.equal(s.ports, undefined, `${name} publish cổng`);
  });
}

test("ac220_4 repo không chứa file trong thư mục secrets", () => {
  assert.equal(run("git", ["ls-files", "--", "deploy/*/secrets/*", "**/secrets/*"]).trim(), "");
});

test("ac220_4 dev vẫn chạy được không cần secret ngoài repo (mật khẩu mặc định chỉ ở deploy/dev)", () => {
  const c = config("dev");
  assert.equal(c.services["database-postgres"].environment.POSTGRES_PASSWORD, "minibox");
  assert.doesNotMatch(readFileSync(join(root, "deploy", "compose.yaml"), "utf8"), /PASS(WORD)?:/);
});

test("ac220_4 ac243_2 Caddy chung (media công khai: cache header dài chỉ cho 200): nối mạng edge của cả hai môi trường, route theo hostname, staging chỉ qua Tailscale", () => {
  const c = JSON.parse(run("docker", [...caddyArgs, "config", "--format", "json"]));
  const caddy = c.services["infra-caddy"];
  assert.deepEqual(Object.values(c.networks).map((n) => n.name).sort(), ["minibox-production-edge", "minibox-staging-edge"]);
  assert.deepEqual(caddy.ports.map((p) => p.target).sort(), [443, 443, 80]);
  const file = readFileSync(join(root, "deploy", "caddy", "Caddyfile"), "utf8");
  // #607: shop.<domain>/api/* tới bff-shop, còn lại tới Next shop.
  for (const env of ENVS) assert.match(file, new RegExp(`reverse_proxy /api/\\* minibox-${env}-bff-shop:8080\\s+reverse_proxy minibox-${env}-frontend-shop:3000`));
  // #606: admin.<domain>/api/* tới bff-admin, còn lại tới Next admin.
  for (const env of ENVS) assert.match(file, new RegExp(`reverse_proxy /api/\\* minibox-${env}-bff-admin:8080\\s+reverse_proxy minibox-${env}-frontend-admin:3000`));
  assert.match(file, /\{\$STAGING_SHOP_HOST\} \{\s*import staging/);
  assert.match(file, /not remote_ip 100\.64\.0\.0\/10/);
  const directives = file.replace(/^\s*#.*$/gm, "");
  assert.doesNotMatch(directives, /backend-|\/health|\.well-known/, "chỉ frontend được route ra ngoài");
  // Ngoại lệ: media công khai — chỉ prefix public/ của bucket content-media, chỉ GET/HEAD, bỏ query, cache dài chỉ cho 200, CSP sandbox.
  const media = directives.match(/\(media\) \{[\s\S]*?\n\}/)?.[0] ?? "";
  assert.match(media, /handle_path \/media\/\*/);
  assert.match(media, /not method GET HEAD/);
  assert.ok(media.includes("not path_regexp ^/[0-9a-f]+\\.(avif|webp|jpg)$"), "chỉ tên dạng <sha256>.<đuôi>");
  assert.match(media, /rewrite \* \/content-media\/public\{path\}/);
  assert.match(media, /@ok status 200[\s\S]*max-age=31536000, immutable/);
  assert.match(media, /Content-Security-Policy "default-src 'none'; sandbox"/);
  for (const env of ENVS) {
    assert.match(file, new RegExp(`import media minibox-${env}-infra-seaweedfs`));
    assert.deepEqual(config(env).services["infra-seaweedfs"].networks && Object.keys(config(env).services["infra-seaweedfs"].networks).sort(), ["default", "edge"]);
  }
  for (const env of ENVS)
    assert.match(readFileSync(join(root, "deploy", env, "compose.yaml"), "utf8"), new RegExp(`name: minibox-${env}-edge\\s+external: true`));
});

test("ac220_4 Caddyfile hợp lệ (caddy validate)", () => {
  const caddy = JSON.parse(run("docker", [...caddyArgs, "config", "--format", "json"])).services["infra-caddy"];
  const env = Object.entries(caddy.environment).flatMap(([k, v]) => ["-e", `${k}=${v}`]);
  const r = spawnSync("docker", ["run", "--rm", "-v", `${join(root, "deploy", "caddy")}:/etc/caddy:ro`, ...env, caddy.image, "caddy", "validate", "--config", "/etc/caddy/Caddyfile"], { encoding: "utf8" });
  assert.equal(r.status, 0, r.stderr);
  assert.match(r.stdout + r.stderr, /Valid configuration/);
});
