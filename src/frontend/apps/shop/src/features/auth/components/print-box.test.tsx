import { cleanup, render } from "@testing-library/react";
import { useEffect } from "react";
import { afterEach, expect, test } from "vitest";
import { PERK_COUNT, PrintProvider, PrintStage, usePrint } from "./print-box";

afterEach(cleanup);

test("ac663 ưu đãi quay quanh khối hộp trên vòng quỹ đạo nét đứt, cách đều nhau", () => {
  const { container } = render(
    <PrintProvider unlocked={1}>
      <PrintStage title="auth.perk.title" lead="auth.perk.title" />
    </PrintProvider>,
  );
  expect(container.querySelector(".perk-ring")).toBeTruthy();
  const angles = [...container.querySelectorAll<HTMLElement>(".perk-slot")].map((slot) => parseFloat(slot.style.getPropertyValue("--a")));
  expect(angles).toHaveLength(PERK_COUNT);
  angles.forEach((angle, i) => expect(angle - angles[0]!).toBe((360 / PERK_COUNT) * i));
});

/** Đưa box về trạng thái đã in xong (bỏ qua mở màn). */
const Printed = () => {
  const { set } = usePrint();
  useEffect(() => set({ progress: 1 }), [set]);
  return null;
};

test("ac663 khối hộp ở trang đăng nhập có chữ M trên mặt phải", () => {
  const { container } = render(
    <PrintProvider>
      <Printed />
      <PrintStage title="auth.perk.title" lead="auth.perk.title" />
    </PrintProvider>,
  );
  const mark = container.querySelector('[data-print-source] [data-face="mark"]');
  expect(mark).toBeTruthy();
  const xs = mark!.getAttribute("points")!.split(" ").map((point) => Number(point.split(",")[0]));
  expect(Math.min(...xs)).toBeGreaterThan(0);
});
