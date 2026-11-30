"use client";
// Điểm nhấn màn xác thực của shop (#514): "hộp của bạn" in 3D từng lớp. Đăng ký = in hộp (mỗi trường điền xong in thêm lớp,
// đầu phun chạy qua lại); xác minh email = mở nắp, quyền lợi tài khoản bay ra; đăng nhập = hộp đã in xong đang chờ.
// Chỉ transform/opacity; theme.css tắt chuyển động khi người dùng bật giảm chuyển động.
import { CoinsIcon, CubeIcon, HeartIcon, PackageIcon } from "@phosphor-icons/react";
import { createContext, type ReactNode, useContext, useMemo, useState } from "react";
import { type AuthTextKey, useAuthText } from "./auth-text";

const LAYERS = 10;
const K = Math.sqrt(3) / 2;
const S = 10;

/** Trạng thái hộp: `progress` 0..1 là phần đã in, `open` là nắp đã mở. */
type PrintState = { progress: number; open: boolean };

const Ctx = createContext<{ state: PrintState; set: (s: Partial<PrintState>) => void }>({ state: { progress: 1, open: false }, set: () => {} });

/**
 * Giữ trạng thái hộp in cho cả trang (form cập nhật, hình minh hoạ đọc).
 *
 * @param props - `initial` là trạng thái ban đầu theo trang (đăng ký bắt đầu từ 0); `children` là nội dung.
 * @returns Provider.
 */
export const PrintProvider = ({ initial, children }: { initial: PrintState; children: ReactNode }) => {
  const [state, setState] = useState(initial);
  const value = useMemo(() => ({ state, set: (s: Partial<PrintState>) => setState((p) => ({ ...p, ...s })) }), [state]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
};

/**
 * Đọc/ghi trạng thái hộp in.
 *
 * @returns `state` hiện tại và `set` để cập nhật một phần.
 */
export const usePrint = () => useContext(Ctx);

const band = (side: -1 | 1, a: number, b: number) =>
  `${side * K * S},${S / 2 - a * S} 0,${S - a * S} 0,${S - b * S} ${side * K * S},${S / 2 - b * S}`;
const top = (h: number) => {
  const d = (1 - h) * S;
  return `0,${-S + d} ${K * S},${-S / 2 + d} 0,${d} ${-K * S},${-S / 2 + d}`;
};

/** Hộp isometric in từng lớp: lớp đã in tô màu chính, lớp chưa in là khung mờ; nắp bật khi `open`. */
const Box3D = ({ progress, open, className }: PrintState & { className?: string }) => {
  const printed = Math.round(progress * LAYERS);
  const done = printed >= LAYERS;
  const h = printed / LAYERS;
  return (
    <svg viewBox="-11 -19 22 32" className={className} aria-hidden strokeLinejoin="round">
      {/* bục trưng bày */}
      <ellipse cx="0" cy="11.2" rx="10.5" ry="1.6" fill="var(--color-foreground)" opacity="0.12" />
      {Array.from({ length: LAYERS }, (_, i) => {
        const on = i < printed;
        const [a, b] = [i / LAYERS, (i + 1) / LAYERS];
        return (
          <g key={i} className="transition-opacity duration-300 ease-out-box" opacity={on ? 1 : 0.18}>
            <polygon points={band(-1, a, b)} fill={on ? "var(--color-primary)" : "none"} fillOpacity={0.92} stroke="var(--color-primary)" strokeWidth={0.12} strokeDasharray={on ? undefined : "0.6 0.5"} />
            <polygon points={band(1, a, b)} fill={on ? "var(--color-primary)" : "none"} fillOpacity={0.68} stroke="var(--color-primary)" strokeWidth={0.12} strokeDasharray={on ? undefined : "0.6 0.5"} />
          </g>
        );
      })}
      {/* viền mờ của nắp: thấy trước hình hộp sẽ in xong */}
      {!done && <polygon points={top(1)} fill="none" stroke="var(--color-primary)" strokeWidth={0.12} strokeDasharray="0.6 0.5" opacity={0.3} />}
      {/* mặt trên của lớp đang in (lưới infill) */}
      {!done && printed > 0 && <polygon points={top(h)} fill="var(--color-accent)" stroke="var(--color-primary)" strokeWidth={0.15} />}
      {/* đầu phun chạy qua lại trên lớp đang in */}
      {!done && (
        <g style={{ transform: `translateY(${(1 - h) * S - S}px)` }} className="transition-transform duration-300 ease-out-box">
          <g className="print-nozzle">
            <rect x="-1.4" y="-6.2" width="2.8" height="2.4" rx="0.4" fill="var(--color-foreground)" opacity="0.85" />
            <polygon points="-0.7,-3.8 0.7,-3.8 0,-2.6" fill="var(--color-highlight)" />
          </g>
        </g>
      )}
      {/* lòng hộp: lộ ra khi nắp mở */}
      {done && <polygon points={top(1)} fill="var(--color-foreground)" fillOpacity={0.55} stroke="var(--color-primary)" strokeWidth={0.2} />}
      {/* nắp: hiện khi in xong, bật lên khi mở (bản lề ở cạnh sau) */}
      {done && (
        <g className={open ? "print-lid print-lid-open" : "print-lid"}>
          <polygon points={top(1)} fill="var(--color-primary)" stroke="var(--color-primary-foreground)" strokeOpacity={0.35} strokeWidth={0.2} />
          <polyline points={`${(-K * S) / 2},${(-S * 3) / 4} ${(K * S) / 2},${-S / 4}`} stroke="var(--color-highlight)" strokeWidth={1.1} opacity={0.9} />
        </g>
      )}
    </svg>
  );
};

const PERKS: { icon: typeof CoinsIcon; key: AuthTextKey }[] = [
  { icon: PackageIcon, key: "auth.perk.orders" },
  { icon: CubeIcon, key: "auth.perk.files" },
  { icon: CoinsIcon, key: "auth.perk.minixu" },
  { icon: HeartIcon, key: "auth.perk.wishlist" },
];

/**
 * Sân khấu hộp in bên trái màn xác thực (từ 1024px): hộp trên bục, quyền lợi tài khoản bay ra khi nắp mở, dòng trạng thái
 * đọc được bằng trình đọc màn hình.
 *
 * @param props - `title`, `lead` là key chuỗi tiêu đề và câu dẫn của sân khấu.
 * @returns Phần minh hoạ (ẩn dưới 1024px).
 */
export const PrintStage = ({ title, lead }: { title: AuthTextKey; lead: AuthTextKey }) => {
  const t = useAuthText();
  const { state } = usePrint();
  const done = state.progress >= 1;
  const status = state.open ? t("auth.print.opened") : done ? t("auth.print.ready") : t("auth.print.printing").replace("{percent}", String(Math.round(state.progress * 100)));
  return (
    <section aria-labelledby="print-title" className="relative hidden flex-col items-center justify-center gap-6 px-10 py-12 lg:flex">
      <div className="relative w-full max-w-md">
        <Box3D {...state} className="mx-auto h-auto w-80 xl:w-96" />
        <ul className="absolute inset-0">
          {PERKS.map(({ icon: Icon, key }, i) => (
            <li
              key={key}
              style={{ animationDelay: `${250 + i * 120}ms` }}
              className={`perk-${i} absolute flex items-center gap-2 rounded-box border border-border bg-surface px-3 py-2 text-sm font-medium shadow-box-2 ${state.open ? "animate-pop" : "invisible opacity-0"}`}
            >
              <Icon aria-hidden weight="duotone" className="size-5 shrink-0 text-primary" />
              {t(key)}
            </li>
          ))}
        </ul>
      </div>
      <div className="w-full max-w-md space-y-3 rounded-lg border border-border bg-surface/90 p-5 shadow-box-1 backdrop-blur-sm chamfer">
        <h2 id="print-title" className="font-display text-2xl font-bold tracking-tight text-balance">
          {t(title)}
        </h2>
        <p className="text-sm text-muted">{t(lead)}</p>
        <div className="space-y-1.5">
          <div className="h-1.5 overflow-hidden rounded-full bg-surface-sunken">
            <div className="h-full origin-left rounded-full bg-primary transition-transform duration-500 ease-out-box" style={{ transform: `scaleX(${state.progress})` }} />
          </div>
          <p role="status" className="font-mono text-xs text-muted">
            {status}
          </p>
        </div>
      </div>
    </section>
  );
};

/**
 * Hộp in nhỏ cho mobile (dưới 1024px), đặt cạnh logo trong thẻ form; cùng trạng thái với {@link PrintStage}.
 *
 * @returns Hình hộp nhỏ (ẩn từ 1024px).
 */
export const PrintBadge = () => {
  const { state } = usePrint();
  return <Box3D {...state} className="h-14 w-auto lg:hidden" />;
};
