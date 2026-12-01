// @vitest-environment node
import { expect, test } from "vitest";
import { MENU, visibleMenu } from "./menu";

test("ac208_3 menu ba vùng chỉ hiện mục người dùng có quyền (ở bất kỳ phạm vi nào)", () => {
  const items = visibleMenu({ "wh:2": ["inventory.receipt.create"], "*": ["ops.error.read"] });
  expect(items.map((i) => i.label)).toEqual(["Kho", "Lỗi hệ thống"]);
  expect(items.map((i) => i.group)).toEqual(["Nghiệp vụ", "Kỹ thuật và tích hợp"]);
});

test("ac208_3 ba vùng theo BRD §13; mỗi mục khai ít nhất một mã quyền", () => {
  expect([...new Set(MENU.map((i) => i.group))]).toEqual(["Nghiệp vụ", "Cài đặt hệ thống và chính sách", "Kỹ thuật và tích hợp"]);
  for (const i of MENU) expect(i.perms.length).toBeGreaterThan(0);
});

// Đọc quyền từ access token (token hỏng → rỗng) nằm ở bff-admin: TestQuyenDocTuAccessTokenFailClosed (#606).
test("ac208_3 không quyền → menu rỗng (fail-closed)", () => {
  expect(visibleMenu({})).toEqual([]);
});

test("#587 đường dẫn admin tiếng Anh, giữ nhãn tiếng Việt", () => {
  expect(MENU.map((i) => i.href)).toEqual([
    "/reports", "/orders", "/customers", "/production", "/inventory", "/qc", "/support", "/purchasing", "/finance", "/products", "/content",
    "/settings/roles", "/settings/system", "/settings/finance", "/settings/translations", "/settings/languages",
    "/tech/integrations", "/tech/jobs", "/tech/errors", "/tech/audit",
  ]);
  expect(MENU.find((i) => i.href === "/settings/languages")?.label).toBe("Ngôn ngữ");
});
