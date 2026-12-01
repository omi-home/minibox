import { expect, test } from "vitest";
import { translator } from "./index";

test("translator: thiếu key trả key, thay {tên}", () => {
  const t = translator({ hi: "Chào {name}, {n} món" });
  expect(t("hi", { name: "An", n: 2 })).toBe("Chào An, 2 món");
  expect(t("hi")).toBe("Chào {name}, {n} món");
  expect(t("missing")).toBe("missing");
});
