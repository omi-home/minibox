// Sinh type TS từ contracts/openapi/<svc>.yaml (spec-first, CR #595) hoặc <svc>.json (service .NET chưa port) vào
// src/generated/<svc>.ts (spec §6.5). Không sửa tay file sinh;
// contracts/tests/clients.test.mjs (ac212_3) chạy lại script này và fail nếu kết quả khác bản đã commit.
import { mkdirSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import openapiTS, { astToString } from "openapi-typescript";

const contracts = new URL("../../../../../contracts/openapi/", import.meta.url);
const out = new URL("../src/generated/", import.meta.url);

// Xoá hết để service bị gỡ khỏi contracts cũng mất client.
rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
// Service đang port theo phần có cả <svc>.json (bản .NET đang chạy) và <svc>.yaml (route đã port sang Go): client theo .json
// tới khi task port cuối xoá .json.
const files = readdirSync(contracts).filter((f) => /\.(json|yaml)$/.test(f));
for (const file of files.filter((f) => !(f.endsWith(".yaml") && files.includes(f.replace(/\.yaml$/, ".json")))).sort()) {
  const ast = await openapiTS(new URL(file, contracts));
  const header = `// File sinh bởi packages/api-clients/scripts/gen.mjs từ contracts/openapi/${file} — không sửa tay.\n`;
  const target = new URL(file.replace(/\.(json|yaml)$/, ".ts"), out);
  writeFileSync(target, header + astToString(ast));
  console.log(`sinh ${fileURLToPath(target)}`);
}
