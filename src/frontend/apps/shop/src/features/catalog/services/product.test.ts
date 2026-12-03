import { expect, test } from "vitest";
import type { ProductPage } from "@/lib/bff";
import { categoryTrail, choose, imagesOf, initialSelection, isPurchasable, isValueSelectable, pickRendition, selectedVariant } from "./product";

const variant = (id: string, color: string, size: string, price: number | null = 1000, labels = ["in_stock"]) => ({
  id,
  sku: id,
  options: { color, size },
  price,
  hasFile: false,
  labels,
});
const redSmall = variant("red-s", "red", "s", null);
const redLarge = variant("red-l", "red", "l");
const blueSmall = variant("blue-s", "blue", "s", 900, ["out_of_stock"]);
const page: ProductPage = {
  id: "p",
  locale: "vi",
  name: "Đèn",
  description: null,
  slug: "den",
  categoryId: "dino",
  taxonIds: [],
  options: [
    { code: "color", label: "Màu", values: [{ code: "red", label: "Đỏ" }, { code: "blue", label: "Xanh" }] },
    { code: "size", label: "Cỡ", values: [{ code: "s", label: "Nhỏ" }, { code: "l", label: "Lớn" }] },
  ],
  specs: [],
  variants: [redSmall, redLarge, blueSmall],
  images: [
    { variantId: null, alt: "chung", width: 10, height: 10, renditions: [] },
    { variantId: "red-l", alt: "đỏ lớn", width: 10, height: 10, renditions: [] },
  ],
  safety: { warning: null, usage: null, claims: [] },
  alternates: [],
};

test("ac250_2 biến thể vô hiệu (chưa có giá, hết hàng, tổ hợp không có) không chọn được; chọn sẵn biến thể mua được đầu tiên", () => {
  expect(isPurchasable(redSmall)).toBe(false);
  expect(isPurchasable(blueSmall)).toBe(false);
  expect(initialSelection(page)).toEqual({ color: "red", size: "l" });
  expect(isValueSelectable(page, "size", "s")).toBe(false); // red-s chưa có giá, blue-s hết hàng
  expect(isValueSelectable(page, "color", "blue")).toBe(false); // blue-s hết hàng, blue-l không có
  expect(isValueSelectable(page, "size", "l")).toBe(true);
  expect(selectedVariant(page, { color: "red", size: "l" })?.id).toBe("red-l");
  expect(selectedVariant(page, { color: "red" })).toBeUndefined();
  expect(initialSelection({ ...page, variants: [redSmall] })).toEqual({});
  const more = { ...page, variants: [...page.variants, variant("blue-l", "blue", "l"), variant("blue-m", "blue", "m")] };
  expect(choose(more, { color: "red", size: "l" }, "color", "blue")).toEqual({ color: "blue", size: "l" }); // giữ cỡ đang chọn
  expect(choose(more, { color: "red", size: "l" }, "size", "m")).toEqual({ color: "blue", size: "m" }); // đổi màu để mua được
  const single = { ...page, options: [], variants: [{ ...redLarge, options: {} }] };
  expect(selectedVariant(single, {})?.id).toBe("red-l");
});

test("ảnh của biến thể đứng trước ảnh chung, ảnh của biến thể khác bị ẩn; chọn bản webp đủ rộng", () => {
  expect(imagesOf(page, "red-l").map((image) => image.alt)).toEqual(["đỏ lớn", "chung"]);
  expect(imagesOf(page, undefined).map((image) => image.alt)).toEqual(["chung"]);
  const renditions = [
    { width: 480, format: "webp", path: "/a" },
    { width: 480, format: "jpeg", path: "/b" },
    { width: 1200, format: "webp", path: "/c" },
    { width: 1600, format: "webp", path: "/d" },
  ];
  expect(pickRendition(renditions, 960)?.path).toBe("/c");
  expect(pickRendition(renditions.slice(0, 2), 960)?.path).toBe("/a");
  expect(pickRendition([], 960)).toBeUndefined();
});

test("đường dẫn danh mục từ gốc tới danh mục của sản phẩm", () => {
  type Tree = Parameters<typeof categoryTrail>[0];
  const node = (id: string, children: Tree = []): Tree[number] => ({ id, locale: "vi", name: id, description: null, slug: id, children });
  const tree: Tree = [node("toys", [node("dino")]), node("decor")];
  expect(categoryTrail(tree, "dino").map((category) => category.id)).toEqual(["toys", "dino"]);
  expect(categoryTrail(tree, "missing")).toEqual([]);
});
