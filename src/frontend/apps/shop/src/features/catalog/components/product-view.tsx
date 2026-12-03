"use client";
import { translator } from "@minibox/api-clients";
import { Alert, Badge, Button, formatPrice, Price, ProductMedia, RadioGroup, Sheet, SheetClose, SheetContent, SpecLabel, type Tone } from "@minibox/ui";
import { useEffect, useState, useSyncExternalStore } from "react";
import type { Currency, ProductPage } from "@/lib/bff";
import { CURRENCY_COOKIE, cookieValue, currencyOf, subscribeCurrency } from "@/lib/preferences";
import type { StoreTextKey } from "@/lib/store-copy";
import { choose, imagesOf, initialSelection, isPurchasable, isValueSelectable, pickRendition, type Selection, selectedVariant } from "../services/product";

/** Thuộc tính của {@link ProductView}: chỉ dữ liệu tuần tự hoá được. */
export type ProductViewProps = {
  /** Locale của trang (định dạng số tiền). */
  locale: string;
  /** Dữ liệu trang sản phẩm của bff-shop. */
  page: ProductPage;
  /** Chuỗi đã dịch theo key `product.*` và `catalog.price.*` (mẫu `{x}` thay ở client). */
  text: Partial<Record<StoreTextKey, string>>;
};

type Translate = (key: StoreTextKey, values?: Record<string, string | number>) => string;

/** Sắc thái nhãn cung cấp. */
const LABEL_TONES: Record<string, Tone> = { in_stock: "success", made_to_order: "info", out_of_stock: "danger" };

/**
 * Phần tương tác của trang sản phẩm: ảnh (theo biến thể đang chọn), tên, nhãn cung cấp, giá VND kèm quy đổi ước tính theo tiền
 * tệ khách chọn, bộ chọn biến thể (từ tablet hiện tại chỗ; mobile mở sheet), nút mua (mobile nằm ở thanh dính đáy, trên điều
 * hướng dưới), thông số, cảnh báo an toàn và mô tả. Biến thể không mua được (chưa có giá, hết hàng, tổ hợp không có) không chọn được.
 *
 * @param props - {@link ProductViewProps}.
 * @returns Nội dung trang sản phẩm.
 * @remarks ponytail: nút "Thêm vào giỏ" chưa làm gì, giỏ hàng gắn ở #527.
 */
export const ProductView = ({ locale, page, text }: ProductViewProps) => {
  const t: Translate = translator(text);
  const [selection, setSelection] = useState<Selection>(() => initialSelection(page));
  const [sheetOpen, setSheetOpen] = useState(false);
  const currency = useDisplayCurrency();
  const variant = selectedVariant(page, selection);
  const purchasable = variant !== undefined && isPurchasable(variant);
  const anyPurchasable = page.variants.some(isPurchasable);
  const change = (code: string, value: string) => setSelection(choose(page, selection, code, value));
  const summary = page.options.map((option) => option.values.find((value) => value.code === selection[option.code])?.label).filter(Boolean).join(" · ");
  const buyLabel = purchasable ? t("product.buy") : anyPurchasable ? t("product.buy.choose") : t("product.buy.unavailable");
  // ponytail: chưa thêm giỏ (#527); khi chưa chọn đủ thì mở bộ chọn.
  const buy = () => {
    if (!purchasable) setSheetOpen(true);
  };
  const safety = page.safety;
  const hasSafety = Boolean(safety.warning || safety.usage || safety.claims.length > 0);

  return (
    <div className="grid gap-6 sm:grid-cols-2 sm:gap-8 lg:gap-12">
      <Gallery page={page} variantId={variant?.id} t={t} />
      <div className="flex flex-col gap-5">
        <header className="flex flex-col gap-3">
          <h1 className="font-display text-2xl font-semibold text-balance sm:text-3xl">{page.name}</h1>
          <Labels page={page} variant={variant} t={t} />
          <PriceBlock locale={locale} page={page} variant={variant} currency={currency} t={t} />
        </header>
        {page.options.length > 0 && (
          <>
            <div className="hidden flex-col gap-4 sm:flex">
              <OptionPicker page={page} selection={selection} onChange={change} t={t} />
            </div>
            <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-surface p-3 sm:hidden">
              <p className="text-sm">{summary ? t("product.selection", { summary }) : t("product.selection.none")}</p>
              <Button variant="secondary" onClick={() => setSheetOpen(true)}>
                {t("product.selection.change")}
              </Button>
            </div>
          </>
        )}
        <Button className="hidden sm:inline-flex sm:self-start" disabled={!anyPurchasable} onClick={buy}>
          {buyLabel}
        </Button>
        <Specs locale={locale} page={page} variant={variant} t={t} />
        {hasSafety && (
          <Alert tone="warning" title={t("product.safety")}>
            <div className="flex flex-col gap-2">
              {safety.warning && <p className="whitespace-pre-line">{safety.warning}</p>}
              {safety.usage && <p className="whitespace-pre-line">{safety.usage}</p>}
              {safety.claims.length > 0 && (
                <ul className="list-disc pl-5">
                  {safety.claims.map((claim) => (
                    <li key={claim.kind + claim.statement}>{claim.statement}</li>
                  ))}
                </ul>
              )}
            </div>
          </Alert>
        )}
        {page.description && (
          <section aria-labelledby="product-description" className="flex flex-col gap-2">
            <h2 id="product-description" className="font-display text-lg font-semibold">
              {t("product.description")}
            </h2>
            <p className="max-w-prose whitespace-pre-line text-muted">{page.description}</p>
          </section>
        )}
      </div>
      {/* Mobile: nút mua dính đáy, ngay trên điều hướng dưới (4.25rem + safe area). */}
      <div aria-hidden className="h-20 sm:hidden" />
      <div className="fixed inset-x-0 bottom-[calc(4.25rem+env(safe-area-inset-bottom))] z-sticky flex items-center gap-3 border-t border-border bg-surface/95 px-4 py-3 backdrop-blur-md sm:hidden">
        <div className="min-w-0 flex-1">
          <PriceBlock locale={locale} page={page} variant={variant} currency={currency} t={t} compact />
        </div>
        <Button disabled={!anyPurchasable} onClick={buy}>
          {buyLabel}
        </Button>
      </div>
      <Sheet open={sheetOpen} onOpenChange={setSheetOpen}>
        <SheetContent
          title={t("product.options")}
          footer={
            <SheetClose asChild>
              <Button>{t("product.sheet.done")}</Button>
            </SheetClose>
          }
        >
          <PriceBlock locale={locale} page={page} variant={variant} currency={currency} t={t} />
          <OptionPicker page={page} selection={selection} onChange={change} t={t} />
        </SheetContent>
      </Sheet>
    </div>
  );
};

/** Ảnh chính theo biến thể đang chọn và hàng ảnh nhỏ để đổi ảnh; chưa có ảnh thì khối thay thế. */
const Gallery = ({ page, variantId, t }: { page: ProductPage; variantId: string | undefined; t: Translate }) => {
  const images = imagesOf(page, variantId);
  // Chỉ số ảnh gắn với biến thể đã chọn lúc bấm; đổi biến thể thì về ảnh đầu.
  const [chosen, setChosen] = useState({ variantId, index: 0 });
  const index = chosen.variantId === variantId ? Math.min(chosen.index, Math.max(images.length - 1, 0)) : 0;
  const current = images[index];
  return (
    <section aria-label={t("product.images")} className="flex flex-col gap-3">
      <ProductMedia key={current ? pickRendition(current.renditions, 960)?.path : "none"} src={current && pickRendition(current.renditions, 960)?.path} alt={current?.alt ?? page.name} aspect="portrait" fit="cover" />
      {images.length > 1 && (
        <ul className="flex flex-wrap gap-2">
          {images.map((image, position) => (
            <li key={pickRendition(image.renditions, 160)?.path ?? position}>
              <button
                type="button"
                aria-label={t("product.image.show", { index: position + 1 })}
                aria-pressed={position === index}
                onClick={() => setChosen({ variantId, index: position })}
                className="chamfer-sm block size-16 overflow-hidden rounded-sm border border-border aria-pressed:border-primary aria-pressed:ring-2 aria-pressed:ring-primary"
              >
                {/* eslint-disable-next-line @next/next/no-img-element -- ảnh đã tối ưu sẵn ở content (/media, cache dài). */}
                <img src={pickRendition(image.renditions, 160)?.path} alt="" className="size-full object-cover" />
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
};

/**
 * Tem thông số: mã SKU của biến thể đang chọn rồi các thuộc tính mô tả (chất liệu, công suất…) theo thứ tự của nhóm; số định dạng
 * theo locale kèm đơn vị, có/không dịch theo locale, nhiều giá trị nối bằng dấu phẩy.
 */
const Specs = ({ locale, page, variant, t }: { locale: string; page: ProductPage; variant: ProductPage["variants"][number] | undefined; t: Translate }) => {
  const number = new Intl.NumberFormat(locale.startsWith("vi") ? "vi-VN" : locale);
  const display = (spec: ProductPage["specs"][number]) =>
    spec.values
      .map((value) => {
        if (spec.dataType === "boolean") return value === "true" ? t("product.spec.yes") : t("product.spec.no");
        if (spec.dataType === "number" && value !== "" && Number.isFinite(Number(value))) return [number.format(Number(value)), spec.unit].filter(Boolean).join(" ");
        return value;
      })
      .join(", ");
  const items = [...(variant ? [{ label: t("product.sku"), value: variant.sku }] : []), ...page.specs.map((spec) => ({ label: spec.label, value: display(spec) }))];
  if (items.length === 0) return null;
  return (
    <section aria-labelledby="product-specs" className="flex flex-col gap-2">
      <h2 id="product-specs" className="font-display text-lg font-semibold">
        {t("product.specs")}
      </h2>
      <SpecLabel className="self-start" items={items} />
    </section>
  );
};

/** Nhãn cung cấp của biến thể đang chọn (có sẵn / in theo đơn / hết hàng) và nhãn có file in 3D. */
const Labels = ({ page, variant, t }: { page: ProductPage; variant: ProductPage["variants"][number] | undefined; t: Translate }) => {
  const labels = variant?.labels ?? [];
  const hasFile = variant ? variant.hasFile : page.variants.some((item) => item.hasFile);
  if (labels.length === 0 && !hasFile) return null;
  return (
    <ul className="flex flex-wrap gap-2">
      {labels.map((label) => (
        <li key={label}>
          <Badge tone={LABEL_TONES[label] ?? "neutral"}>{t(`product.label.${label}` as StoreTextKey)}</Badge>
        </li>
      ))}
      {hasFile && (
        <li>
          <Badge>{t("product.label.hasFile")}</Badge>
        </li>
      )}
    </ul>
  );
};

/** Thuộc tính của {@link PriceBlock}. */
type PriceBlockProps = {
  locale: string;
  page: ProductPage;
  variant: ProductPage["variants"][number] | undefined;
  /** Tiền tệ hiển thị khách chọn kèm tỷ giá; `undefined` = VND hoặc chưa tải được tỷ giá. */
  currency: Currency | undefined;
  t: Translate;
  /** Bản gọn ở thanh dính đáy: chữ nhỏ hơn, không kèm câu "ước tính". */
  compact?: boolean;
};

/**
 * Tiền tệ hiển thị khách chọn (cookie, đổi ngay khi khách chọn ở header) kèm tỷ giá từ `/api/currencies` (chỉ tải khi khác VND).
 *
 * @returns Tiền tệ; VND hoặc chưa có tỷ giá thì `undefined`.
 */
const useDisplayCurrency = (): Currency | undefined => {
  const code = useSyncExternalStore(subscribeCurrency, () => currencyOf(cookieValue(CURRENCY_COOKIE)), () => "VND");
  const [currencies, setCurrencies] = useState<Currency[]>([]);
  const needsRates = code !== "VND" && currencies.length === 0;
  useEffect(() => {
    if (!needsRates) return;
    const controller = new AbortController();
    fetch("/api/currencies", { signal: controller.signal })
      .then((response) => (response.ok ? (response.json() as Promise<Currency[]>) : []))
      .then(setCurrencies)
      .catch(() => undefined);
    return () => controller.abort();
  }, [needsRates]);
  return code === "VND" ? undefined : currencies.find((currency) => currency.code === code);
};

/**
 * Giá VND của biến thể đang chọn (chưa chọn đủ thì "Từ" giá thấp nhất), kèm số quy đổi ước tính khi khách chọn tiền tệ khác và
 * có tỷ giá.
 */
const PriceBlock = ({ locale, page, variant, currency, t, compact }: PriceBlockProps) => {
  const prices = page.variants.filter(isPurchasable).map((item) => item.price as number);
  const value = variant ? variant.price : prices.length > 0 ? Math.min(...prices) : null;
  if (value === null) return <p className="font-display text-lg font-semibold">{t("catalog.price.none")}</p>;
  const estimate = formatPrice(value, { locale, currency }).estimate;
  return (
    <div className="flex flex-col gap-0.5">
      <div className="flex items-baseline gap-2">
        {!variant && <span className="text-sm text-muted">{t("catalog.price.from")}</span>}
        <Price value={value} size={compact ? "md" : "lg"} />
      </div>
      {estimate && (
        <p className="text-sm text-muted">
          <span className="tabular-nums">{estimate}</span>
          {!compact && <> · {t("product.price.estimate")}</>}
        </p>
      )}
    </div>
  );
};

/** Bộ chọn biến thể: mỗi thuộc tính một hàng chip (cỡ, màu…); giá trị không còn biến thể mua được bị khoá, gạch ngang, đọc kèm chữ "hết". */
const OptionPicker = ({ page, selection, onChange, t }: { page: ProductPage; selection: Selection; onChange: (code: string, value: string) => void; t: Translate }) =>
  page.options.map((option) => (
    <RadioGroup
      key={option.code}
      label={option.label}
      variant="chips"
      value={selection[option.code] ?? ""}
      onValueChange={(value) => onChange(option.code, value)}
      options={option.values.map((value) => {
        const disabled = !isValueSelectable(page, option.code, value.code);
        return { value: value.code, label: value.label, disabled, description: disabled ? t("product.option.unavailable") : undefined };
      })}
    />
  ));
