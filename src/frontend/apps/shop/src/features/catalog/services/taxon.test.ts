// @vitest-environment node
import { expect, test } from "vitest";
import type { Storefront } from "@/lib/bff";
import { activeFilterCount, findTaxon, parseFilters, searchQuery, serializeFilters } from "./taxon";

const node = (id: string, slug: string, children: Storefront["categories"] = []) => ({ id, locale: "vi", name: id, description: null, slug, children });
const storefront: Storefront = {
  categories: [node("toys", "do-choi", [node("dino", "khung-long")]), node("decor", "trang-tri")],
  collections: [{ id: "winter", locale: "vi", name: "Mùa đông", description: null, slug: "mua-dong" }],
};

test("ac250_1 tìm danh mục theo slug ở mọi cấp kèm đường dẫn cha; bộ sưu tập theo slug; không có thì null", () => {
  expect(findTaxon(storefront, "category", "khung-long")).toMatchObject({ taxon: { id: "dino" }, trail: [{ id: "toys" }] });
  expect(findTaxon(storefront, "category", "do-choi")).toMatchObject({ taxon: { id: "toys" }, trail: [] });
  expect(findTaxon(storefront, "collection", "mua-dong")).toMatchObject({ taxon: { id: "winter" }, trail: [] });
  expect(findTaxon(storefront, "category", "mua-dong")).toBeNull();
  expect(findTaxon(storefront, "collection", "do-choi")).toBeNull();
});

test("ac250_1 bộ lọc đọc từ query URL, bỏ giá trị sai; ghi lại chỉ phần đã đặt, thứ tự cố định", () => {
  const filters = parseFilters(new URLSearchParams("sort=price_asc&minPrice=1000&maxPrice=abc&inStock=true&needsPrint=1&hasFile=true&categoryId=x&lung=tung"));
  expect(filters).toEqual({ sort: "price_asc", minPrice: 1000, inStock: true, hasFile: true, categoryId: "x" });
  expect(parseFilters(new URLSearchParams("sort=lung-tung&minPrice=-5"))).toEqual({});
  expect(serializeFilters({ hasFile: true, sort: "newest", minPrice: 0, inStock: false })).toBe("sort=newest&minPrice=0&hasFile=true");
  expect(activeFilterCount({ sort: "newest", minPrice: 5, maxPrice: 9, inStock: true })).toBe(2);
});

test("ac250_1 tham số gửi bff-shop: điều kiện của trang thắng bộ lọc, locale vi bỏ trống", () => {
  expect(searchQuery("vi", { categoryId: "toys" }, { categoryId: "khac", sort: "rating" })).toEqual({ categoryId: "toys", sort: "rating" });
  expect(searchQuery("en", { taxonId: "winter" }, { categoryId: "toys" })).toEqual({ locale: "en", taxonId: "winter", categoryId: "toys" });
});
