/*
 * Nhận diện Minibox (spec #448 §5, #663): logo là khối hộp isometric chữ M (cùng hình hộp in ở màn đăng nhập); biểu tượng tải là khối isometric 30° vẽ bằng currentColor
 * (ba mặt độ đậm khác nhau) nên theo màu chữ của nơi đặt (nút, trang).
 */
import { type ComponentProps } from "react";
import { cx } from "./cx";

/** Ba mặt (trên, trái, phải) của khối isometric trên lưới 32×32, tâm (16, 17). */
const faces = {
  top: "16,4 28,11 16,18 4,11",
  left: "4,11 16,18 16,30 4,23",
  right: "28,11 16,18 16,30 28,23",
};

/**
 * Khối hộp chữ M của logo, cùng hình với hộp in ở màn đăng nhập shop (print-box.tsx, cạnh 10, góc 30°): hai mặt bên có vân lớp in,
 * nắp dày dán băng keo hổ phách, chữ M trên mặt phải. Ba nhóm: thân, nắp (bật mở định kỳ), hoa giấy (tung ra khi nắp mở). Màu và
 * chuyển động đặt ở theme.css `.logo-cube`. Một nguồn cho cả {@link Logo} (JSX) và {@link flyToCart} (chuỗi SVG).
 */
const cubeParts: [part: string, shapes: [tag: "polygon" | "polyline" | "path" | "rect", face: string, geometry: Record<string, string>][]][] = [
  [
    "body",
    [
      ["polygon", "left", { points: "-8.66,-5 0,0 0,10 -8.66,5" }],
      ["polygon", "right", { points: "0,0 8.66,-5 8.66,5 0,10" }],
      ["path", "layers", { d: "M-8.66 -2L0 3L8.66 -2M-8.66 0.5L0 5.5L8.66 0.5M-8.66 3L0 8L8.66 3" }],
      ["polyline", "mark", { points: "1.73,7.6 1.73,0.6 4.33,2.5 6.93,-2.4 6.93,4.6" }],
    ],
  ],
  // Lòng hộp lộ ra khi nắp bật: đáy tối, hai vách sau (mặt trong), viền miệng bốn cạnh giữ khối có chiều sâu.
  [
    "inside",
    [
      ["polygon", "hollow", { points: "0,-10 8.66,-5 0,0 -8.66,-5" }],
      ["polygon", "wall-left", { points: "-8.66,-5 0,-10 0,-6 -8.66,-1" }],
      ["polygon", "wall-right", { points: "0,-10 8.66,-5 8.66,-1 0,-6" }],
      ["polygon", "rim", { points: "0,-10 8.66,-5 0,0 -8.66,-5" }],
    ],
  ],
  // Hoa giấy nằm sẵn trong miệng hộp (sau nắp), CSS bắn mỗi mảnh theo hướng riêng (:nth-child).
  ["confetti", Array.from({ length: 8 }, (_, i) => ["rect", `confetti-${i}`, { x: "-0.6", y: "-6.4", width: "1.2", height: "0.7", rx: "0.15" }])],
  [
    "lid",
    [
      ["polygon", "lid-left", { points: "-8.66,-6.1 0,-1.1 0,0 -8.66,-5" }],
      ["polygon", "lid-right", { points: "0,-1.1 8.66,-6.1 8.66,-5 0,0" }],
      ["polygon", "lid-top", { points: "0,-11.1 8.66,-6.1 0,-1.1 -8.66,-6.1" }],
      ["polyline", "tape", { points: "-4.33,-8.6 4.33,-3.6 4.33,-2.5" }],
    ],
  ],
];
const cubeViewBox = "-9.2 -11.6 18.4 22.2";

/** Khối hộp chữ M dạng chuỗi SVG cho phần tử dựng ngoài React ({@link flyToCart}). */
const cubeMarkup = `<svg viewBox="${cubeViewBox}">${cubeParts
  .map(
    ([part, shapes]) =>
      `<g data-part="${part}">${shapes
        .map(([tag, face, geometry]) => `<${tag} data-face="${face}" ${Object.entries(geometry).map(([name, value]) => `${name}="${value}"`).join(" ")}/>`)
        .join("")}</g>`,
  )
  .join("")}</svg>`;

/** Thuộc tính của {@link Logo}. */
export type LogoProps = {
  /** Kèm chữ "inibox.vn" nối sau khối chữ M (bản đầy đủ đọc "Minibox.vn"); mặc định có. Tắt để còn bản rút gọn: chỉ khối M. */
  withWordmark?: boolean;
  /** Tên đọc cho trình đọc màn hình; mặc định "Minibox" (đổi khi logo là link, vd. "Về trang chủ Minibox"). */
  title?: string;
  /** Class cho khung ngoài (cỡ chữ quyết định cỡ logo: khối cao 1.7em). Đổi màu khối bằng biến `--cube-face`, `--cube-ink`. */
  className?: string;
  /** `inverse` khi đặt trên mảng thương hiệu xanh rừng (`bg-brand`): chữ sáng, khối đảo màu, ".vn" hổ phách. */
  tone?: "default" | "inverse";
};

/**
 * Logo Minibox: khối hộp isometric chữ M trên mặt phải, vân lớp in, nắp dán băng keo, cùng hình hộp in ở màn đăng nhập shop.
 * Khi tải, khối được in dựng từ dưới lên theo từng lớp rồi đậy nắp; sau đó cứ vài giây nắp bật mở, hoa giấy tung ra rồi nắp đậy lại
 * (theme.css `.logo-cube`). Bản đầy đủ nối chữ "inibox.vn" ngay sau khối để đọc thành "Minibox.vn". Giảm chuyển động: hiện ngay khối
 * đã đậy nắp, không in, không tung hoa.
 *
 * @param props - {@link LogoProps}.
 * @returns Khung logo có vai trò ảnh và tên đọc; khối và chữ bên trong ẩn với trình đọc màn hình.
 */
export const Logo = ({ withWordmark = true, title = "Minibox", className, tone = "default" }: LogoProps) => {
  const inverse = tone === "inverse";
  return (
    <span
      role="img"
      aria-label={title}
      className={cx(
        "inline-flex items-center gap-[0.03em]",
        inverse ? "text-brand-foreground [&_.logo-cube]:[--cube-face:var(--color-brand-foreground)] [&_.logo-cube]:[--cube-ink:var(--color-brand)]" : "text-foreground",
        className,
      )}
    >
      <span aria-hidden className="logo-cube">
        <svg viewBox={cubeViewBox}>
          {cubeParts.map(([part, shapes]) => (
            <g key={part} data-part={part}>
              {shapes.map(([Tag, face, geometry]) => (
                <Tag key={face} data-face={face} {...geometry} />
              ))}
            </g>
          ))}
        </svg>
      </span>
      {withWordmark && (
        <span aria-hidden className="logo-word font-display text-[1.125em] font-bold leading-none tracking-tight">
          <span className="logo-word-ink">
            inibox<span className={cx("text-[0.72em]", inverse ? "text-highlight" : "text-primary")}>.vn</span>
          </span>
          {/* Đầu phun máy in 3D: nâng theo lớp đang in (logo-nozzle), chạy qua lại mỗi lớp (span con). */}
          <span className="logo-nozzle">
            <span />
          </span>
        </span>
      )}
    </span>
  );
};

/**
 * Hiệu ứng thêm vào giỏ: một hộp Minibox (khối chữ M) bật lên từ `source`, bay theo đường vòng vào phần tử `[data-cart-target]`
 * (nút giỏ trên header, {@link ShopShell} đã gắn sẵn), rồi giỏ nảy nhẹ. Chỉ để trang trí: không chặn thao tác, bỏ qua khi người dùng
 * bật giảm chuyển động hoặc trang không có giỏ. Gọi sau khi thêm giỏ thành công; cập nhật số trong giỏ khi promise xong.
 *
 * @param source - Phần tử hộp bay ra (nút "Thêm vào giỏ" hoặc ảnh sản phẩm).
 * @returns Promise xong khi hộp đã vào giỏ, hoặc ngay lập tức nếu bỏ qua hiệu ứng.
 */
export const flyToCart = async (source: Element) => {
  const target = document.querySelector("[data-cart-target]");
  const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
  if (!target || reduced || typeof source.animate !== "function") return;

  const size = 32;
  const from = source.getBoundingClientRect();
  const to = target.getBoundingClientRect();
  const x0 = from.left + from.width / 2 - size / 2;
  const y0 = from.top + from.height / 2 - size / 2;
  const dx = to.left + to.width / 2 - size / 2 - x0;
  const dy = to.top + to.height / 2 - size / 2 - y0;
  // Đỉnh vòng bay cao hơn điểm cao nhất 110px nhưng không vượt mép trên màn hình (giỏ thường nằm sát đỉnh trên header).
  const peak = Math.max(Math.min(y0, y0 + dy) - 110, 12) - y0;

  // Lớp ngoài chạy ngang đều, lớp giữa lên rồi rơi: hai chuyển động ghép thành đường parabol.
  const outer = document.createElement("span");
  outer.className = "cart-fly";
  outer.setAttribute("aria-hidden", "true");
  Object.assign(outer.style, { left: `${x0}px`, top: `${y0}px`, fontSize: `${size / 1.15}px` });
  outer.innerHTML = `<span><span class="logo-cube">${cubeMarkup}</span></span>`;
  document.body.append(outer);

  const duration = 800;
  outer.animate([{ transform: "translateX(0)" }, { transform: `translateX(${dx}px)` }], { duration, easing: "cubic-bezier(0.3, 0, 0.6, 1)" });
  const arc = (outer.firstElementChild as HTMLElement).animate(
    [
      { transform: "translateY(0) scale(0.5)", opacity: 0, easing: "cubic-bezier(0.2, 0.7, 0.4, 1)" },
      { transform: `translateY(${peak}px) scale(1.15)`, opacity: 1, offset: 0.42, easing: "cubic-bezier(0.6, 0, 0.8, 0.4)" },
      { transform: `translateY(${dy}px) scale(0.3)`, opacity: 0.85 },
    ],
    { duration },
  );
  await arc.finished.catch(() => undefined);
  outer.remove();
  target.animate([{ transform: "scale(1)" }, { transform: "scale(1.22) rotate(-6deg)" }, { transform: "scale(0.96)" }, { transform: "scale(1)" }], {
    duration: 420,
    easing: "cubic-bezier(0.32, 0.72, 0, 1)",
  });
};

const sizes = { sm: "size-4", md: "size-8", lg: "size-14" };

/** Thuộc tính của {@link CubeLoader}. */
export type CubeLoaderProps = {
  /** Cỡ: `sm` trong nút, `md` trong khối nội dung (mặc định), `lg` cả trang. */
  size?: keyof typeof sizes;
  /** Nhãn cho trình đọc màn hình; mặc định "Đang tải". Truyền `null` khi đặt trong phần tử đã báo bận (nút `aria-busy`). */
  label?: string | null;
  /** Class bổ sung (màu theo `text-*`). */
  className?: string;
};

/**
 * Khối lập phương quay từng nấc 120° (các mặt đổi chỗ như lật hộp), thay cho vòng quay tròn.
 * Đứng yên khi người dùng bật giảm chuyển động.
 *
 * @param props - {@link CubeLoaderProps}.
 * @returns Biểu tượng tải, có `role="status"` khi có nhãn.
 */
export const CubeLoader = ({ size = "md", label = "Đang tải", className }: CubeLoaderProps) => {
  const a11y: ComponentProps<"svg"> = label === null ? { "aria-hidden": true } : { role: "status", "aria-label": label };
  return (
    <svg viewBox="0 0 32 34" className={cx(sizes[size], "shrink-0", className)} {...a11y}>
      <g className="origin-[16px_17px] animate-cube-spin">
        <polygon points={faces.top} fill="currentColor" />
        <polygon points={faces.left} fill="currentColor" fillOpacity={0.45} />
        <polygon points={faces.right} fill="currentColor" fillOpacity={0.7} />
      </g>
    </svg>
  );
};
