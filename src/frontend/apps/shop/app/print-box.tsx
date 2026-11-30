"use client";
// Điểm nhấn màn xác thực của shop (#514): "hộp Minibox của bạn". Mở màn: hộp in nhanh từng lớp, nắp từ từ bật ra, rồi tiêu đề,
// thẻ ưu đãi, ô nhập, nút lần lượt bay từ miệng hộp vào thẻ form (useFlyOut). Đăng ký: mỗi bước điền mở khoá một ưu đãi.
// Chỉ transform/opacity; giảm chuyển động thì hiện ngay trạng thái cuối.
import { CheckCircleIcon, CoinsIcon, CubeIcon, HeartIcon, LockSimpleIcon, PackageIcon } from "@phosphor-icons/react";
import { createContext, type ReactNode, type RefObject, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { type AuthTextKey, useAuthText } from "./auth-text";

const LAYERS = 10;
const K = Math.sqrt(3) / 2;
const S = 10;
const EASE = "cubic-bezier(0.32, 0.72, 0, 1)";

/** Trạng thái hộp: `progress` 0..1 phần đã in, `open` nắp đã mở, `unlocked` số ưu đãi đã mở khoá (`undefined` = không hiện ưu đãi). */
type PrintState = { progress: number; open: boolean; unlocked?: number };

const Ctx = createContext<{ state: PrintState; set: (s: Partial<PrintState>) => void }>({ state: { progress: 1, open: true }, set: () => {} });

/**
 * Giữ trạng thái hộp cho cả trang (form cập nhật, hình minh hoạ và thẻ ưu đãi đọc).
 *
 * @param props - `unlocked` là số ưu đãi mở khoá ban đầu (`undefined` thì trang không hiện ưu đãi); `children` là nội dung.
 * @returns Provider; hộp bắt đầu chưa in, đóng nắp (mở màn chạy ở {@link useFlyOut}).
 */
export const PrintProvider = ({ unlocked, children }: { unlocked?: number; children: ReactNode }) => {
  const [state, setState] = useState<PrintState>({ progress: 0, open: false, unlocked });
  const set = useCallback((s: Partial<PrintState>) => setState((p) => ({ ...p, ...s })), []);
  const value = useMemo(() => ({ state, set }), [state, set]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
};

/**
 * Đọc/ghi trạng thái hộp.
 *
 * @returns `state` hiện tại và `set` (ổn định giữa các lần render) để cập nhật một phần.
 */
export const usePrint = () => useContext(Ctx);

/** Phần tử cần bay: con trực tiếp của thẻ, đi sâu vào `form` và phần tử có `data-fly-group`. */
const targets = (el: Element): HTMLElement[] =>
  [...el.children].flatMap((c) => (c.tagName === "FORM" || c.hasAttribute("data-fly-group") ? targets(c) : [c as HTMLElement]));

/**
 * Mở màn của màn xác thực: in hộp từng lớp, mở nắp, rồi từng phần trong thẻ form bay từ miệng hộp đang hiển thị (sân khấu hoặc
 * hộp nhỏ trên mobile) vào chỗ. Phần tử gốc có class `intro` (CSS ẩn nội dung thẻ) cho tới khi các phần bắt đầu bay.
 *
 * @param root - Phần tử bao trang (chứa `[data-print-source]` và `[data-fly-card]`).
 */
export const useFlyOut = (root: RefObject<HTMLElement | null>) => {
  const { set } = usePrint();
  useEffect(() => {
    const el = root.current;
    if (!el) return;
    const timers: ReturnType<typeof setTimeout>[] = [];
    const at = (ms: number, f: () => void) => timers.push(setTimeout(f, ms));
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) {
      at(0, () => set({ progress: 1, open: true }));
      el.classList.remove("intro");
      return () => timers.forEach(clearTimeout);
    }
    const step = 70;
    for (let i = 1; i <= LAYERS; i++) at(i * step, () => set({ progress: i / LAYERS }));
    at(LAYERS * step + 150, () => set({ open: true }));
    at(LAYERS * step + 750, () => {
      const source = [...el.querySelectorAll("[data-print-source]")].map((s) => s.getBoundingClientRect()).find((r) => r.width > 0);
      const card = el.querySelector("[data-fly-card]");
      if (source && card) {
        // Miệng hộp ở khoảng 1/3 chiều cao hình.
        const [sx, sy] = [source.left + source.width / 2, source.top + source.height / 3];
        targets(card).forEach((t, i) => {
          const r = t.getBoundingClientRect();
          const [dx, dy] = [sx - (r.left + r.width / 2), sy - (r.top + r.height / 2)];
          t.animate(
            [
              { transform: `translate(${dx}px, ${dy}px) scale(0.15) rotate(-12deg)`, opacity: 0 },
              { transform: `translate(${dx * 0.3}px, ${dy * 0.3 - 40}px) scale(0.8) rotate(4deg)`, opacity: 1, offset: 0.6 },
              { transform: "none", opacity: 1 },
            ],
            { duration: 820, delay: i * 90, easing: EASE, fill: "backwards" },
          );
        });
      }
      el.classList.remove("intro");
    });
    return () => timers.forEach(clearTimeout);
  }, [root, set]);
};

const band = (side: -1 | 1, a: number, b: number) =>
  `${side * K * S},${S / 2 - a * S} 0,${S - a * S} 0,${S - b * S} ${side * K * S},${S / 2 - b * S}`;
const top = (h: number) => {
  const d = (1 - h) * S;
  return `0,${-S + d} ${K * S},${-S / 2 + d} 0,${d} ${-K * S},${-S / 2 + d}`;
};

/** Hộp isometric in từng lớp: lớp đã in tô màu chính, lớp chưa in là khung mờ; nắp từ từ bật quanh cạnh sau khi `open`. */
const Box3D = ({ progress, open, className }: Pick<PrintState, "progress" | "open"> & { className?: string }) => {
  const printed = Math.round(progress * LAYERS);
  const done = printed >= LAYERS;
  const h = printed / LAYERS;
  return (
    <svg viewBox="-11 -19 22 32" className={className} aria-hidden strokeLinejoin="round" data-print-source>
      <ellipse cx="0" cy="11.2" rx="10.5" ry="1.6" fill="var(--color-foreground)" opacity="0.12" />
      {Array.from({ length: LAYERS }, (_, i) => {
        const on = i < printed;
        const [a, b] = [i / LAYERS, (i + 1) / LAYERS];
        const face = (side: -1 | 1, alpha: number) => (
          <polygon points={band(side, a, b)} fill={on ? "var(--color-primary)" : "none"} fillOpacity={alpha} stroke="var(--color-primary)" strokeWidth={0.12} strokeDasharray={on ? undefined : "0.6 0.5"} />
        );
        return (
          <g key={i} className="transition-opacity duration-200 ease-out-box" opacity={on ? 1 : 0.32}>
            {face(-1, 0.92)}
            {face(1, 0.68)}
          </g>
        );
      })}
      {!done && <polygon points={top(1)} fill="none" stroke="var(--color-primary)" strokeWidth={0.12} strokeDasharray="0.6 0.5" opacity={0.3} />}
      {!done && printed > 0 && <polygon points={top(h)} fill="var(--color-accent)" stroke="var(--color-primary)" strokeWidth={0.15} />}
      {!done && (
        <g style={{ transform: `translateY(${(1 - h) * S - S}px)` }} className="transition-transform duration-200 ease-out-box">
          <g className="print-nozzle">
            <rect x="-1.4" y="-6.2" width="2.8" height="2.4" rx="0.4" fill="var(--color-foreground)" opacity="0.85" />
            <polygon points="-0.7,-3.8 0.7,-3.8 0,-2.6" fill="var(--color-highlight)" />
          </g>
        </g>
      )}
      {done && <polygon points={top(1)} fill="var(--color-foreground)" fillOpacity={0.55} stroke="var(--color-primary)" strokeWidth={0.2} />}
      {done && (
        <g className={open ? "print-lid print-lid-open" : "print-lid"}>
          <polygon points={top(1)} fill="var(--color-primary)" stroke="var(--color-primary-foreground)" strokeOpacity={0.35} strokeWidth={0.2} />
          <polyline points={`${(-K * S) / 2},${(-S * 3) / 4} ${(K * S) / 2},${-S / 4}`} stroke="var(--color-highlight)" strokeWidth={1.1} opacity={0.9} />
        </g>
      )}
    </svg>
  );
};

/**
 * Sân khấu hộp bên trái màn xác thực (từ 1024px): hộp trên bục, tiêu đề, câu dẫn và dòng trạng thái đọc được.
 *
 * @param props - `title`, `lead` là key chuỗi tiêu đề và câu dẫn của sân khấu.
 * @returns Phần minh hoạ (ẩn dưới 1024px).
 */
export const PrintStage = ({ title, lead }: { title: AuthTextKey; lead: AuthTextKey }) => {
  const t = useAuthText();
  const { state } = usePrint();
  const status = state.open ? t("auth.print.opened") : state.progress >= 1 ? t("auth.print.ready") : t("auth.print.printing").replace("{percent}", String(Math.round(state.progress * 100)));
  return (
    <section aria-labelledby="print-title" className="relative hidden flex-col items-center justify-center gap-6 px-10 py-12 lg:flex">
      <Box3D {...state} className="h-auto w-80 xl:w-96" />
      <div className="chamfer w-full max-w-md animate-rise space-y-3 rounded-lg border border-border bg-surface/90 p-5 shadow-box-1 backdrop-blur-sm">
        <h2 id="print-title" className="font-display text-2xl font-bold tracking-tight text-balance">
          {t(title)}
        </h2>
        <p className="text-sm text-muted">{t(lead)}</p>
        <p role="status" className="font-mono text-xs text-muted">
          {status}
        </p>
      </div>
    </section>
  );
};

/**
 * Hộp nhỏ cho mobile (dưới 1024px), cạnh logo trong thẻ form; cùng trạng thái với {@link PrintStage}, là nơi các phần bay ra.
 *
 * @returns Hình hộp nhỏ (ẩn từ 1024px).
 */
export const PrintBadge = () => {
  const { state } = usePrint();
  return <Box3D {...state} className="h-16 w-auto lg:hidden" />;
};

const PERKS: { icon: typeof CoinsIcon; key: AuthTextKey }[] = [
  { icon: PackageIcon, key: "auth.perk.orders" },
  { icon: HeartIcon, key: "auth.perk.wishlist" },
  { icon: CubeIcon, key: "auth.perk.files" },
  { icon: CoinsIcon, key: "auth.perk.minixu" },
];

/** Số ưu đãi tài khoản. */
export const PERK_COUNT = PERKS.length;

/**
 * Lưới ưu đãi tài khoản trong thẻ form (mỗi thẻ bay ra từ hộp ở mở màn): thẻ đã mở khoá có màu và dấu tick, thẻ còn khoá mờ
 * với ổ khoá; mở khoá thì thẻ bật lên.
 *
 * @returns Lưới ưu đãi, hoặc không gì khi trang không hiện ưu đãi.
 */
export const PerkGrid = () => {
  const t = useAuthText();
  const { state } = usePrint();
  if (state.unlocked === undefined) return null;
  const unlocked = state.unlocked;
  return (
    <section aria-labelledby="perk-title" className="space-y-2.5" data-fly-group>
      <div className="flex items-baseline justify-between gap-3">
        <h2 id="perk-title" className="text-sm font-semibold">
          {t("auth.perk.title")}
        </h2>
        <p role="status" className="font-mono text-xs text-muted tabular-nums">
          {t("auth.perk.count").replace("{n}", String(unlocked)).replace("{total}", String(PERK_COUNT))}
        </p>
      </div>
      <ul className="grid grid-cols-2 gap-2" data-fly-group>
        {PERKS.map(({ icon: Icon, key }, i) => {
          const on = i < unlocked;
          return (
            <li
              key={`${key}-${on}`}
              className={`chamfer-sm relative flex min-h-14 items-center gap-2 rounded-box border px-2.5 py-2 text-xs leading-snug ${
                on ? "animate-pop border-primary/40 bg-accent text-accent-foreground shadow-box-1" : "border-dashed border-border-strong bg-surface-sunken text-muted"
              }`}
            >
              <Icon aria-hidden weight="duotone" className={`size-5 shrink-0 ${on ? "text-primary" : ""}`} />
              <span className="flex-1">{t(key)}</span>
              {on ? <CheckCircleIcon aria-hidden weight="fill" className="size-4 shrink-0 text-primary" /> : <LockSimpleIcon aria-hidden className="size-4 shrink-0" />}
              <span className="sr-only">{on ? t("auth.perk.unlocked") : t("auth.perk.locked")}</span>
            </li>
          );
        })}
      </ul>
    </section>
  );
};
