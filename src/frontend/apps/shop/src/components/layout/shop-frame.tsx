"use client";
import { type BottomNavItem, ShopShell } from "@minibox/ui";
import Link from "next/link";
import type { ReactNode } from "react";

/** Thuộc tính của {@link ShopFrame}: chỉ dữ liệu tuần tự hoá được để Server Component truyền vào. */
export type ShopFrameProps = {
  /** Mục điều hướng chính. */
  nav: BottomNavItem[];
  /** Đường dẫn trang chủ theo locale. */
  homeHref: string;
  /** Đường dẫn giỏ hàng theo locale. */
  cartHref: string;
  /** Nhãn đã dịch; `cart` là mẫu có `{count}`. */
  labels: { skip: string; navigation: string; home: string; cart: string };
  /** Nội dung footer. */
  footer: ReactNode;
  /** Nội dung trang. */
  children: ReactNode;
};

/**
 * Cầu client cho `ShopShell`: gắn `next/link` và hàm nhãn giỏ ở phía client (hàm không đi qua ranh giới server → client được).
 *
 * @param props - {@link ShopFrameProps}.
 * @returns Khung trang shop.
 */
export const ShopFrame = ({ nav, homeHref, cartHref, labels, footer, children }: ShopFrameProps) => (
  <ShopShell
    nav={nav}
    link={Link}
    homeHref={homeHref}
    cartHref={cartHref}
    labels={{ ...labels, cart: (count) => labels.cart.replace("{count}", String(count)) }}
    footer={footer}
  >
    {children}
  </ShopShell>
);
