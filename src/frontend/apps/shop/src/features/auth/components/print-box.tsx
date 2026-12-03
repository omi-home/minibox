"use client";
// Điểm nhấn màn xác thực của shop (#514): "box Minibox của bạn". Mở màn: box in từng lớp, nắp từ từ bật ra, các ưu đãi tài khoản
// bay ra quay quanh box, rồi tiêu đề, ô nhập, nút lần lượt bay từ miệng box vào thẻ form (useFlyOut). Đăng ký: mỗi bước điền mở
// khoá một ưu đãi. Chỉ transform/opacity; giảm chuyển động thì hiện ngay trạng thái cuối, quỹ đạo đứng yên.
import { CheckCircleIcon, CoinsIcon, CubeIcon, HeartIcon, LockSimpleIcon, PackageIcon } from "@phosphor-icons/react";
import { createContext, type CSSProperties, type ReactNode, type RefObject, useCallback, useContext, useEffect, useId, useMemo, useState } from "react";
import { type AuthTextKey, useAuthText } from "./auth-text";

const LAYERS = 12;
const K = Math.sqrt(3) / 2;
const S = 10;
const LID = 1.1;
const EASE = "cubic-bezier(0.32, 0.72, 0, 1)";

/** Trạng thái box: `progress` 0..1 phần đã in, `open` nắp đã mở, `unlocked` số ưu đãi đã mở khoá (`undefined` = không hiện ưu đãi). */
type PrintState = { progress: number; open: boolean; unlocked?: number };

const Ctx = createContext<{ state: PrintState; set: (s: Partial<PrintState>) => void }>({ state: { progress: 1, open: true }, set: () => {} });

/**
 * Giữ trạng thái box cho cả trang (form cập nhật, hình minh hoạ và ưu đãi đọc).
 *
 * @param props - `unlocked` là số ưu đãi mở khoá ban đầu (`undefined` thì trang không hiện ưu đãi); `children` là nội dung.
 * @returns Provider; box bắt đầu chưa in, đóng nắp (mở màn chạy ở {@link useFlyOut}).
 */
export const PrintProvider = ({ unlocked, children }: { unlocked?: number; children: ReactNode }) => {
  const [state, setState] = useState<PrintState>({ progress: 0, open: false, unlocked });
  const set = useCallback((s: Partial<PrintState>) => setState((p) => ({ ...p, ...s })), []);
  const value = useMemo(() => ({ state, set }), [state, set]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
};

/**
 * Đọc/ghi trạng thái box.
 *
 * @returns `state` hiện tại và `set` (ổn định giữa các lần render) để cập nhật một phần.
 */
export const usePrint = () => useContext(Ctx);

/** Phần tử cần bay: con trực tiếp của thẻ, đi sâu vào `form` và phần tử có `data-fly-group`. */
const targets = (el: Element): HTMLElement[] =>
  [...el.children].flatMap((c) => (c.tagName === "FORM" || c.hasAttribute("data-fly-group") ? targets(c) : [c as HTMLElement]));

/**
 * Mở màn của màn xác thực: in box từng lớp, nắp từ từ mở (ưu đãi bay ra quỹ đạo), rồi từng phần trong thẻ form bay chậm từ miệng
 * box vào chỗ. Phần tử gốc có class `intro` (CSS ẩn nội dung thẻ và ưu đãi) cho tới khi nắp mở.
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
    const step = 90;
    for (let i = 1; i <= LAYERS; i++) at(300 + i * step, () => set({ progress: i / LAYERS }));
    const opened = 300 + LAYERS * step + 300;
    at(opened, () => set({ open: true }));
    at(opened + 1100, () => {
      const source = [...el.querySelectorAll("[data-print-source]")].map((s) => s.getBoundingClientRect()).find((r) => r.width > 0);
      const card = el.querySelector("[data-fly-card]");
      if (source && card) {
        // Miệng box ở khoảng 1/3 chiều cao hình; mỗi phần bay vòng lên rồi hạ xuống chỗ của mình.
        const [sx, sy] = [source.left + source.width / 2, source.top + source.height / 3];
        targets(card).forEach((t, i) => {
          const r = t.getBoundingClientRect();
          const [dx, dy] = [sx - (r.left + r.width / 2), sy - (r.top + r.height / 2)];
          t.animate(
            [
              { transform: `translate(${dx}px, ${dy}px) scale(0.1) rotate(-18deg)`, opacity: 0 },
              { transform: `translate(${dx * 0.55}px, ${dy * 0.55 - 90}px) scale(0.55) rotate(-6deg)`, opacity: 1, offset: 0.45 },
              { transform: `translate(0, -10px) scale(1.03) rotate(1deg)`, opacity: 1, offset: 0.85 },
              { transform: "none", opacity: 1 },
            ],
            { duration: 1500, delay: i * 220, easing: EASE, fill: "backwards" },
          );
        });
      }
      el.classList.remove("intro");
    });
    return () => timers.forEach(clearTimeout);
  }, [root, set]);
};

/** Điểm trên mặt trái (u dọc cạnh trên từ trái sang phải, v từ trên xuống), toạ độ hình học của box. */
const onLeft = (u: number, v: number) => `${-K * S + u * K * S},${-S / 2 + (u * S) / 2 + v * S}`;
/** Điểm trên mặt phải. */
const onRight = (u: number, v: number) => `${u * K * S},${-(u * S) / 2 + v * S}`;
/** Mặt trên ở độ cao `h` (0..1) cộng độ nâng `lift`. */
const rhombus = (h: number, lift = 0) => {
  const d = (1 - h) * S - lift;
  return `0,${-S + d} ${K * S},${-S / 2 + d} 0,${d} ${-K * S},${-S / 2 + d}`;
};
/** Phần đã in (từ đáy lên độ cao `h`) của một mặt. */
const face = (on: typeof onLeft, h: number) => `${on(0, 1 - h)} ${on(1, 1 - h)} ${on(1, 1)} ${on(0, 1)}`;

/** Box isometric in từng lớp: mặt đổ bóng, vân lớp in, chữ M dập nổi, nắp dày bật quanh cạnh sau, lòng box có vách và đáy. */
const Box3D = ({ progress, open, className }: Pick<PrintState, "progress" | "open"> & { className?: string }) => {
  const id = useId();
  const printed = Math.round(progress * LAYERS);
  const done = printed >= LAYERS;
  const h = printed / LAYERS;
  const lines = Array.from({ length: printed }, (_, i) => (i + 1) / LAYERS).filter((v) => v < h);
  return (
    // Khung cân quanh thân box (tâm y ≈ -0.5) để quỹ đạo ưu đãi, đặt giữa khung, quay đúng quanh box.
    <svg viewBox="-12 -17.5 24 34" className={className} aria-hidden strokeLinejoin="round" data-print-source>
      <defs>
        <linearGradient id={`${id}l`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" style={{ stopColor: "var(--color-primary)" }} />
          <stop offset="1" style={{ stopColor: "var(--color-primary)", stopOpacity: 0.82 }} />
        </linearGradient>
        <linearGradient id={`${id}s`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" style={{ stopColor: "var(--shade)", stopOpacity: 0 }} />
          <stop offset="1" style={{ stopColor: "var(--shade)", stopOpacity: 0.28 }} />
        </linearGradient>
        <radialGradient id={`${id}p`}>
          <stop offset="0" style={{ stopColor: "var(--shade)", stopOpacity: 0.3 }} />
          <stop offset="1" style={{ stopColor: "var(--shade)", stopOpacity: 0 }} />
        </radialGradient>
      </defs>
      {/* bóng đổ trên bục */}
      <ellipse cx="0" cy="10.6" rx="12" ry="3" fill={`url(#${id}p)`} />

      {/* lòng box: vách sau và đáy, lộ ra khi nắp mở */}
      {done && (
        <g>
          <polygon points={rhombus(1)} fill="var(--shade)" fillOpacity={0.55} />
          <polygon points={`${-K * S},${-S / 2} 0,${-S} 0,${-S + 4} ${-K * S},${-S / 2 + 4}`} fill="var(--color-primary)" fillOpacity={0.55} />
          <polygon points={`0,${-S} ${K * S},${-S / 2} ${K * S},${-S / 2 + 4} 0,${-S + 4}`} fill="var(--shade)" fillOpacity={0.35} />
        </g>
      )}

      {/* khung mờ của phần chưa in */}
      {!done && (
        <g fill="none" stroke="var(--color-primary)" strokeWidth={0.12} strokeDasharray="0.6 0.5" opacity={0.4}>
          <polygon points={rhombus(1)} />
          <polyline points={`${-K * S},${-S / 2} ${-K * S},${S / 2} 0,${S} ${K * S},${S / 2} ${K * S},${-S / 2}`} />
          <line x1="0" y1="0" x2="0" y2={S} />
        </g>
      )}

      {/* hai mặt đã in: màu chính, mặt phải tối hơn, đổ bóng về đáy, vân lớp in */}
      {printed > 0 && (
        <g>
          <polygon points={face(onLeft, h)} fill={`url(#${id}l)`} />
          <polygon points={face(onRight, h)} fill="var(--color-primary)" />
          <polygon points={face(onRight, h)} fill="var(--shade)" fillOpacity={0.3} />
          <polygon points={face(onLeft, h)} fill={`url(#${id}s)`} />
          <polygon points={face(onRight, h)} fill={`url(#${id}s)`} />
          <g stroke="var(--shade)" strokeOpacity={0.22} strokeWidth={0.1}>
            {lines.map((v) => (
              <g key={v}>
                <line x1={-K * S} y1={-S / 2 + (1 - v) * S} x2={0} y2={(1 - v) * S} />
                <line x1={0} y1={(1 - v) * S} x2={K * S} y2={-S / 2 + (1 - v) * S} />
              </g>
            ))}
          </g>
          {/* cạnh đứng phía trước sáng như mép giấy gấp */}
          <line x1="0" y1={(1 - h) * S} x2="0" y2={S} stroke="var(--color-primary-foreground)" strokeOpacity={0.35} strokeWidth={0.18} />
        </g>
      )}

      {/* lớp đang in: mặt infill và đầu phun quét qua lại */}
      {!done && printed > 0 && (
        <g>
          <polygon points={rhombus(h)} fill="var(--color-accent)" stroke="var(--color-primary)" strokeWidth={0.15} />
          <g stroke="var(--color-primary)" strokeOpacity={0.35} strokeWidth={0.08}>
            {[0.25, 0.5, 0.75].map((f) => {
              const [x, y] = [-K * S + f * K * S, -S / 2 + (1 - h) * S - (f * S) / 2];
              return <line key={f} x1={x} y1={y} x2={x + K * S} y2={y + S / 2} />;
            })}
          </g>
        </g>
      )}
      {!done && (
        <g style={{ transform: `translateY(${(1 - h) * S - S}px)` }} className="transition-transform duration-200 ease-out-box">
          <g className="print-nozzle">
            <rect x="-0.25" y="-12" width="0.5" height="6" fill="var(--color-muted)" opacity="0.6" />
            <rect x="-1.6" y="-6.6" width="3.2" height="2.6" rx="0.5" fill="var(--color-foreground)" opacity="0.88" />
            <polygon points="-0.8,-4 0.8,-4 0,-2.7" fill="var(--color-highlight)" />
          </g>
        </g>
      )}

      {/* chữ M dập nổi trên mặt phải khi in xong (cùng chỗ với khối logo, packages/ui brand.tsx) */}
      {done && (
        <polyline
          data-face="mark"
          points={[onRight(0.26, 0.74), onRight(0.26, 0.3), onRight(0.5, 0.56), onRight(0.74, 0.3), onRight(0.74, 0.74)].join(" ")}
          fill="none"
          stroke="var(--color-primary-foreground)"
          strokeOpacity={0.85}
          strokeWidth={0.9}
          strokeLinecap="round"
          className="animate-[fade_600ms_ease-out_both]"
        />
      )}

      {/* đốm sáng lấp lánh trên miệng box khi mở */}
      {open &&
        [
          [-3, -12.5, 0],
          [2.5, -14, 400],
          [5, -11, 800],
        ].map(([x, y, delay]) => (
          <path
            key={`${x}`}
            d={`M${x} ${y! - 1}L${x! + 0.3} ${y! - 0.3}L${x! + 1} ${y}L${x! + 0.3} ${y! + 0.3}L${x} ${y! + 1}L${x! - 0.3} ${y! + 0.3}L${x! - 1} ${y}L${x! - 0.3} ${y! - 0.3}Z`}
            fill="var(--color-highlight)"
            className="print-sparkle"
            style={{ animationDelay: `${delay}ms` }}
          />
        ))}

      {/* nắp dày: mặt trên + hai mép, băng keo hổ phách; bật quanh cạnh sau */}
      {done && (
        <g className={open ? "print-lid print-lid-open" : "print-lid"}>
          <polygon points={`${-K * S},${-S / 2 - LID} 0,${-LID} 0,0 ${-K * S},${-S / 2}`} fill="var(--color-primary)" />
          <polygon points={`0,${-LID} ${K * S},${-S / 2 - LID} ${K * S},${-S / 2} 0,0`} fill="var(--color-primary)" />
          <polygon points={`0,${-LID} ${K * S},${-S / 2 - LID} ${K * S},${-S / 2} 0,0`} fill="var(--shade)" fillOpacity={0.35} />
          <polygon points={rhombus(1, LID)} fill="var(--color-primary)" />
          <polygon points={rhombus(1, LID)} fill="var(--color-primary-foreground)" fillOpacity={0.12} />
          <polyline points={`${(-K * S) / 2},${(-S * 3) / 4 - LID} ${(K * S) / 2},${-S / 4 - LID} ${(K * S) / 2},${-S / 4}`} fill="none" stroke="var(--color-highlight)" strokeWidth={1.3} />
          <polyline points={`${-K * S},${-S / 2 - LID} 0,${-S - LID} ${K * S},${-S / 2 - LID}`} fill="none" stroke="var(--color-primary-foreground)" strokeOpacity={0.4} strokeWidth={0.15} />
        </g>
      )}
    </svg>
  );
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
 * Ưu đãi quay quanh box như vệ tinh: quỹ đạo tròn nét đứt, tốc độ góc đều, cách đều nhau 360°/số ưu đãi (dưới 1024px chỉ hiện
 * icon); khoá thì mờ có ổ khoá, mở khoá thì bật sáng.
 */
const Orbit = ({ unlocked, open }: { unlocked: number; open: boolean }) => {
  const t = useAuthText();
  return (
    <div data-open={open} className="perk-system pointer-events-none absolute inset-0">
      <div aria-hidden className="perk-ring absolute top-1/2 left-1/2 rounded-full border border-dashed border-primary/35" />
      <ul aria-label={t("auth.perk.title")} className="perk-orbit absolute inset-0">
        {PERKS.map(({ icon: Icon, key }, i) => {
          const on = i < unlocked;
          return (
            <li key={key} className="perk-slot absolute top-1/2 left-1/2" style={{ "--a": `${(i * 360) / PERKS.length - 90}deg`, transitionDelay: `${i * 180}ms` } as CSSProperties}>
              <div className="perk-counter">
                <div
                  key={String(on)}
                  style={{ animationDelay: `${i * 160}ms` }}
                  className={`perk-chip pointer-events-auto flex items-center gap-2 rounded-full border px-2 py-2 text-xs font-medium shadow-box-2 lg:max-w-48 lg:px-3 ${
                    on ? "animate-pop border-primary/40 bg-surface text-foreground" : "border-dashed border-border-strong bg-surface-sunken/90 text-muted"
                  }`}
                >
                  <Icon aria-hidden weight="duotone" className={`size-5 shrink-0 ${on ? "text-primary" : ""}`} />
                  <span className="sr-only lg:not-sr-only">{t(key)}</span>
                  {on ? <CheckCircleIcon aria-hidden weight="fill" className="hidden size-4 text-primary lg:block" /> : <LockSimpleIcon aria-hidden className="hidden size-4 lg:block" />}
                  <span className="sr-only">{on ? t("auth.perk.unlocked") : t("auth.perk.locked")}</span>
                </div>
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
};

/**
 * Sân khấu box: box trên bục, ưu đãi quay quanh, dòng trạng thái đọc được; từ 1024px là cột trái kèm tiêu đề và câu dẫn, dưới
 * 1024px là dải gọn phía trên thẻ form.
 *
 * @param props - `title`, `lead` là key chuỗi tiêu đề và câu dẫn của sân khấu.
 * @returns Sân khấu box.
 */
export const PrintStage = ({ title, lead }: { title: AuthTextKey; lead: AuthTextKey }) => {
  const t = useAuthText();
  const { state } = usePrint();
  const status = state.open ? t("auth.print.opened") : state.progress >= 1 ? t("auth.print.ready") : t("auth.print.printing").replace("{percent}", String(Math.round(state.progress * 100)));
  return (
    <section aria-labelledby="print-title" className="relative flex flex-col items-center justify-center gap-3 px-4 pt-16 lg:gap-8 lg:px-10 lg:py-12">
      <div className="relative grid size-56 place-items-center lg:size-[30rem]">
        <Box3D {...state} className="h-auto w-28 lg:w-64 xl:w-72" />
        {state.unlocked !== undefined && <Orbit unlocked={state.unlocked} open={state.open} />}
      </div>
      <div className="chamfer hidden w-full max-w-md space-y-3 rounded-lg border border-border bg-surface/90 p-5 shadow-box-1 backdrop-blur-sm lg:block">
        <h2 id="print-title" className="font-display text-2xl font-bold tracking-tight text-balance">
          {t(title)}
        </h2>
        <p className="text-sm text-muted">{t(lead)}</p>
      </div>
      <p role="status" className="rounded-full bg-surface/85 px-3 py-1 font-mono text-xs text-muted shadow-box-1 backdrop-blur-sm">
        {status}
        {state.unlocked !== undefined && ` · ${t("auth.perk.count").replace("{n}", String(state.unlocked)).replace("{total}", String(PERK_COUNT))}`}
      </p>
    </section>
  );
};
