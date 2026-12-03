"use client";
import { FunnelSimpleIcon } from "@phosphor-icons/react";
import { translator } from "@minibox/api-clients";
import { Alert, Badge, Box, Button, Checkbox, EmptyState, Input, Price, ProductMedia, RadioGroup, Select, Sheet, SheetClose, SheetContent, SheetTrigger } from "@minibox/ui";
import Link from "next/link";
import { type FormEvent, useEffect, useState, useSyncExternalStore } from "react";
import type { SearchResults } from "@/lib/bff";
import { sectionPath } from "@/lib/seo";
import type { StoreTextKey } from "@/lib/store-copy";
import { activeFilterCount, type Filters, parseFilters, SORTS, type Sort, searchQuery, serializeFilters, type TaxonScope } from "../services/taxon";

/** Lưới hộp sản phẩm: 2 cột mobile, 3 tablet, 3 laptop (cạnh cột lọc), 5 desktop lớn. */
const grid = "grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4 2xl:grid-cols-5";

/** Thuộc tính của {@link ProductBrowser}: chỉ dữ liệu tuần tự hoá được. */
export type ProductBrowserProps = {
  /** Locale của trang. */
  locale: string;
  /** Điều kiện cố định của trang (danh mục hoặc bộ sưu tập). */
  scope: TaxonScope;
  /** Kết quả không lọc lúc dựng trang (ISR); `null` khi BFF lỗi. */
  initial: SearchResults | null;
  /** Danh mục chọn được để lọc (trang bộ sưu tập); rỗng thì không hiện bộ lọc danh mục. */
  categories: { id: string; name: string }[];
  /** Tiền tố đường dẫn trang sản phẩm theo locale (`route.product`). */
  productSection: string;
  /** Chuỗi đã dịch theo key `catalog.*` (mẫu `{x}` thay ở client). */
  text: Partial<Record<StoreTextKey, string>>;
};

type Status = "idle" | "loading" | "error";

/** Kết quả đã tải cho một khoá bộ lọc và một lần thử. */
type Loaded = { key: string; attempt: number; results: SearchResults | null; failed: boolean };

/**
 * Danh sách sản phẩm của trang danh mục/bộ sưu tập kèm sắp xếp và bộ lọc (cách nhận hàng, khoảng giá, danh mục trong bộ sưu tập):
 * cột lọc (kèm sắp xếp) bên trái từ laptop, sheet "Lọc và sắp xếp" dưới laptop, ô sắp xếp cạnh nút mở sheet từ tablet (BRD §5.2). HTML dựng tĩnh với kết quả không lọc; bộ lọc nằm ở
 * query URL (chia sẻ được), đổi bộ lọc thì gọi bff-shop `GET /api/search` từ trình duyệt và cập nhật lưới tại chỗ.
 *
 * @param props - {@link ProductBrowserProps}.
 * @returns Thanh công cụ, cột lọc và lưới sản phẩm với trạng thái tải, trống, lỗi.
 * @remarks ponytail: tối đa 50 biến thể, chưa phân trang (catalog chưa có offset); chưa lọc theo thuộc tính (catalog chưa trả tên
 * thuộc tính công khai). Thêm khi catalog có.
 */
export const ProductBrowser = ({ locale, scope, initial, categories, productSection, text }: ProductBrowserProps) => {
  const t: (key: StoreTextKey, values?: Record<string, string | number>) => string = translator(text);
  // Bộ lọc trong URL (link chia sẻ, quay lại trang) chỉ đọc được ở trình duyệt vì HTML dựng tĩnh không lọc; lựa chọn mới ghi đè.
  const urlQuery = useSyncExternalStore(subscribeNothing, () => window.location.search, () => "");
  const [chosen, setFilters] = useState<Filters>();
  const filters = chosen ?? parseFilters(new URLSearchParams(urlQuery));
  const key = serializeFilters(filters);
  // Kết quả gắn với khoá bộ lọc và lần thử đã tải; đang tải = khoá hoặc lần thử hiện tại chưa có kết quả.
  const [loaded, setLoaded] = useState<Loaded>({ key: "", attempt: 0, results: initial, failed: initial === null });
  const [attempt, setAttempt] = useState(0);
  const scopeKey = JSON.stringify(scope);

  useEffect(() => {
    if (key === "" && attempt === 0) return; // kết quả không lọc đã có trong HTML
    const controller = new AbortController();
    const query = new URLSearchParams(Object.entries(searchQuery(locale, JSON.parse(scopeKey) as TaxonScope, parseFilters(new URLSearchParams(key)))).map(([name, value]) => [name, String(value)]));
    fetch(`/api/search?${query}`, { signal: controller.signal })
      .then((response) => (response.ok ? (response.json() as Promise<SearchResults>) : Promise.reject(new Error(String(response.status)))))
      .then((results) => setLoaded({ key, attempt, results, failed: false }))
      .catch(() => {
        if (!controller.signal.aborted) setLoaded((previous) => ({ ...previous, key, attempt, failed: true }));
      });
    return () => controller.abort();
  }, [key, attempt, locale, scopeKey]);

  const loading = loaded.key !== key || loaded.attempt !== attempt;
  const status: Status = loading ? "loading" : loaded.failed ? "error" : "idle";
  const results = loaded.results;

  const apply = (next: Filters) => {
    setFilters(next);
    const query = serializeFilters(next);
    window.history.replaceState(null, "", query ? `?${query}` : window.location.pathname);
  };
  const change = (patch: Partial<Filters>) => {
    const next = { ...filters, ...patch };
    for (const name of Object.keys(patch) as (keyof Filters)[]) if (patch[name] === undefined || patch[name] === false) delete next[name];
    apply(next);
  };
  const clear = () => apply(filters.sort ? { sort: filters.sort } : {});

  const products = results?.products ?? [];
  const active = activeFilterCount(filters);
  const count = t("catalog.results", { count: products.length });

  const sort = (
    <Select
      label={t("catalog.sort")}
      value={filters.sort ?? "relevance"}
      onChange={(event) => change({ sort: event.target.value === "relevance" ? undefined : (event.target.value as Sort) })}
    >
      {SORTS.map((value) => (
        <option key={value} value={value}>
          {t(`catalog.sort.${value}`)}
        </option>
      ))}
    </Select>
  );
  const panel = <FilterPanel key={key} filters={filters} facets={results?.facets} categories={categories} t={t} onChange={change} />;

  let body;
  if (status === "error")
    body = (
      <Alert
        tone="warning"
        title={t("catalog.error.title")}
        action={
          <Button variant="secondary" onClick={() => setAttempt((value) => value + 1)}>
            {t("catalog.error.retry")}
          </Button>
        }
      >
        {t("catalog.error.description")}
      </Alert>
    );
  else if (products.length === 0 && status !== "loading")
    body = (
      <EmptyState
        title={t("catalog.empty.title")}
        description={active > 0 ? t("catalog.empty.filtered") : t("catalog.empty.description")}
        action={
          active > 0 ? (
            <Button variant="secondary" onClick={clear}>
              {t("catalog.filters.clear")}
            </Button>
          ) : undefined
        }
      />
    );
  else
    body = (
      <ul className={`${grid} transition-opacity ${status === "loading" ? "opacity-60" : ""}`} aria-busy={status === "loading"}>
        {products.map((product) => (
          <li key={product.id}>
            <Box asChild interactive className="flex h-full flex-col gap-3">
              <Link href={sectionPath(locale, productSection, product.slug)}>
                <ProductMedia alt="" className="-mx-1 -mt-1" />
                <div className="flex flex-1 flex-col gap-1">
                  <h3 className="font-display text-base font-semibold text-balance">{product.name}</h3>
                  {product.price === null ? (
                    <p className="text-sm text-muted">{t("catalog.price.none")}</p>
                  ) : (
                    <div className="mt-auto flex items-baseline gap-1.5">
                      {product.variantCount > 1 && <span className="text-sm text-muted">{t("catalog.price.from")}</span>}
                      <Price value={product.price} size="sm" />
                    </div>
                  )}
                </div>
              </Link>
            </Box>
          </li>
        ))}
      </ul>
    );

  return (
    <div className="grid gap-6 lg:grid-cols-[16rem_minmax(0,1fr)] lg:gap-8">
      <aside aria-label={t("catalog.filters")} className="hidden lg:block">
        <div className="sticky top-20 flex flex-col gap-6">
          {sort}
          {panel}
        </div>
      </aside>
      <div className="flex min-w-0 flex-col gap-4">
        <div className="flex min-h-11 flex-wrap items-center justify-between gap-3">
          <p role="status" className="text-sm text-muted">
            {status === "loading" ? t("catalog.loading") : results ? count : ""}
          </p>
          <div className="flex items-end gap-2 lg:hidden">
            <Sheet>
              <SheetTrigger asChild>
                <Button variant="secondary">
                  <FunnelSimpleIcon aria-hidden />
                  {t("catalog.filters.open")}
                  {active > 0 && (
                    <Badge tone="info">
                      <span aria-hidden>{active}</span>
                      <span className="sr-only">{t("catalog.filters.active", { count: active })}</span>
                    </Badge>
                  )}
                </Button>
              </SheetTrigger>
              <SheetContent
                title={t("catalog.filters.open")}
                footer={
                  <>
                    <Button variant="secondary" onClick={clear} disabled={active === 0}>
                      {t("catalog.filters.clear")}
                    </Button>
                    <SheetClose asChild>
                      <Button>{t("catalog.filters.apply", { count: products.length })}</Button>
                    </SheetClose>
                  </>
                }
              >
                <div className="flex flex-col gap-6">
                  {sort}
                  {panel}
                </div>
              </SheetContent>
            </Sheet>
            <div className="hidden w-56 sm:block">{sort}</div>
          </div>
        </div>
        {body}
      </div>
    </div>
  );
};

/** URL chỉ đổi qua chính danh sách này (ghi kèm setState) nên không cần lắng nghe. */
const subscribeNothing = () => () => {};

/** Các nhóm bộ lọc (dùng chung cho cột lọc và sheet); khoảng giá áp dụng khi gửi form. */
const FilterPanel = ({
  filters,
  facets,
  categories,
  t,
  onChange,
}: {
  filters: Filters;
  facets: SearchResults["facets"] | undefined;
  categories: { id: string; name: string }[];
  t: (key: StoreTextKey, values?: Record<string, string | number>) => string;
  onChange: (patch: Partial<Filters>) => void;
}) => {
  const [minPrice, setMinPrice] = useState(filters.minPrice?.toString() ?? "");
  const [maxPrice, setMaxPrice] = useState(filters.maxPrice?.toString() ?? "");
  const number = (value: string) => (/^\d{1,13}$/.test(value.trim()) ? Number(value.trim()) : undefined);
  const invalid = number(minPrice) !== undefined && number(maxPrice) !== undefined && number(minPrice)! > number(maxPrice)!;
  const submitPrice = (event: FormEvent) => {
    event.preventDefault();
    if (!invalid) onChange({ minPrice: number(minPrice), maxPrice: number(maxPrice) });
  };
  const counts = { inStock: facets?.inStock ?? 0, needsPrint: facets?.needsPrint ?? 0, hasFile: facets?.hasFile ?? 0 };
  const present = categories.filter((category) => facets?.categories.some((facet) => facet.categoryId === category.id) || category.id === filters.categoryId);
  return (
    <>
      <fieldset className="flex flex-col">
        <legend className="mb-1 text-sm font-medium">{t("catalog.filter.supply")}</legend>
        {(["inStock", "needsPrint", "hasFile"] as const).map((key) => (
          <Checkbox
            key={key}
            label={t(`catalog.filter.${key}`)}
            checked={filters[key] ?? false}
            disabled={!filters[key] && counts[key] === 0}
            onCheckedChange={(checked) => onChange({ [key]: checked === true })}
          />
        ))}
      </fieldset>
      <form onSubmit={submitPrice} onBlur={(event) => event.currentTarget.contains(event.relatedTarget) || submitPrice(event)} noValidate>
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 text-sm font-medium">{t("catalog.filter.price")}</legend>
          <div className="grid grid-cols-2 gap-2">
            <Input label={t("catalog.filter.minPrice")} inputMode="numeric" value={minPrice} onChange={(event) => setMinPrice(event.target.value)} />
            <Input
              label={t("catalog.filter.maxPrice")}
              inputMode="numeric"
              value={maxPrice}
              onChange={(event) => setMaxPrice(event.target.value)}
              error={invalid ? t("catalog.filter.priceInvalid") : undefined}
            />
          </div>
          <button type="submit" hidden />
        </fieldset>
      </form>
      {present.length > 0 && (
        <RadioGroup
          label={t("catalog.filter.category")}
          value={filters.categoryId ?? ""}
          onValueChange={(value) => onChange({ categoryId: value || undefined })}
          options={[{ value: "", label: t("catalog.filter.allCategories") }, ...present.map((category) => ({ value: category.id, label: category.name }))]}
        />
      )}
    </>
  );
};
