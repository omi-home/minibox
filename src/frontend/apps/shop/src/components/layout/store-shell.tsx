import { CubeIcon, HandCoinsIcon, HouseIcon, NewspaperIcon, SealCheckIcon, SquaresFourIcon, UserIcon } from "@phosphor-icons/react/ssr";
import { Logo } from "@minibox/ui";
import { cookies } from "next/headers";
import Image from "next/image";
import Link from "next/link";
import type { ReactNode } from "react";
import { BUSINESS } from "@/config/business";
import { currentSession, currentStorefront } from "@/lib/bff";
import { getTranslator, locales as enabledLocales } from "@/lib/i18n";
import { CURRENCY_COOKIE, currencyOf, THEME_COOKIE, themeOf } from "@/lib/preferences";
import { localePath } from "@/lib/seo";
import { STORE_TEXT, type StoreTextKey } from "@/lib/store-copy";
import { ShopFrame } from "./shop-frame";

/** Mục điều hướng chính của shop; `account` đổi đích theo phiên. */
export type StoreSection = "home" | "categories" | "collections" | "blog" | "account";

/** Số danh mục/bộ sưu tập tối đa liệt kê ở footer. */
const FOOTER_LINKS = 6;

/**
 * Một ô đối tác ở footer: `logo` là logo chữ đầy đủ (thay tên), `mark` là biểu tượng nhỏ đặt trước tên; file nằm trong
 * `public/brand/partners/`, tải từ trang chính thức của hãng. `label` là tên đầy đủ đọc được (alt, title).
 */
type Partner = { name: string; label: string; logo?: { src: string; width: number; height: number }; mark?: ReactNode };

/** Phương thức thanh toán (BRD §8: chuyển khoản VietQR, COD); `label` là key chuỗi. */
const PAYMENTS: (Omit<Partner, "label"> & { label: StoreTextKey })[] = [
  // Biểu tượng VietQR từ vietqr.net (cổng VietQR của NAPAS); NAPAS không công bố logo chữ riêng.
  { name: "VietQR", label: "shell.payment.vietqr", mark: <Image src="/brand/partners/vietqr.png" alt="" width={86} height={81} sizes="16px" className="h-4 w-auto" /> },
  { name: "COD", label: "shell.payment.cod", mark: <HandCoinsIcon /> },
];

/**
 * Hãng giao hàng Minibox dùng (BRD §9: Minibox chọn hãng theo khả dụng); logo từ ghn.vn, ghtk.vn.
 *
 * @remarks Thêm SPX khi tài khoản được cấp quyền (OPEN-05).
 */
const CARRIERS: Partner[] = [
  { name: "GHN", label: "Giao Hàng Nhanh", logo: { src: "/brand/partners/ghn.png", width: 1120, height: 320 } },
  { name: "GHTK", label: "Giao Hàng Tiết Kiệm", logo: { src: "/brand/partners/ghtk.svg", width: 190, height: 49 } },
];

const legalBadge =
  "chamfer-sm inline-flex items-center gap-1.5 rounded-sm border border-border bg-surface px-2 py-1 font-medium text-foreground [&_svg]:size-4 [&_svg]:text-info";

const footerHeading = "font-display text-xs font-semibold tracking-wide text-foreground uppercase";

const footerLink = "inline-flex min-h-11 items-center rounded-box text-foreground underline-offset-4 hover:underline sm:min-h-0 sm:py-1";

/**
 * Khung trang cửa hàng cho khách: `ShopShell` của design system với chuỗi theo locale; header có tìm kiếm, giao diện, ngôn ngữ,
 * tiền tệ, giỏ, avatar tài khoản (xem {@link ShopFrame}); 4 mục điều hướng dưới trên mobile (header từ tablet bỏ Trang chủ vì logo đã dẫn về,
 * và Tài khoản vì đã có avatar); footer một hàng cột (danh mục, bộ sưu tập, thông tin, ngôn ngữ,
 * ô logo phương thức thanh toán và hãng vận chuyển).
 *
 * @param props - `locale` của trang; `current` là mục điều hướng đang mở; `children` là nội dung trang.
 * @returns Khung trang.
 * @remarks ponytail: Danh mục/Bộ sưu tập trỏ về khối tương ứng ở trang chủ và giỏ chưa có số; Blog và trang thông tin (giới thiệu,
 * dịch vụ, điều khoản, bảo mật, liên hệ) chưa có route. Đổi khi có trang danh mục, giỏ hàng và trang nội dung.
 */
export const StoreShell = async ({ locale, current, children }: { locale: string; current?: StoreSection; children: ReactNode }) => {
  const [t, session, storefront, locales, jar] = await Promise.all([getTranslator(locale), currentSession(), currentStorefront(locale), enabledLocales(), cookies()]);
  const signedIn = session.status === "signed_in";
  const path = (href: string) => localePath(locale, href);
  const nav = [
    { section: "home", href: path("/"), label: t("shell.nav.home"), icon: <HouseIcon /> },
    { section: "categories", href: `${path("/")}#danh-muc`, label: t("shell.nav.categories"), icon: <SquaresFourIcon /> },
    { section: "collections", href: `${path("/")}#bo-suu-tap`, label: t("shell.nav.collections"), icon: <CubeIcon /> },
    { section: "blog", href: path("/blog"), label: t("shell.nav.blog"), icon: <NewspaperIcon /> },
    { section: "account", href: path(signedIn ? "/tai-khoan" : "/login"), label: t("shell.nav.account"), icon: <UserIcon /> },
  ].map(({ section, ...item }) => ({ ...item, current: section === current }));
  const info = [
    { href: path("/gioi-thieu"), label: t("shell.info.about") },
    { href: path("/dich-vu"), label: t("shell.info.services") },
    { href: path("/dieu-khoan"), label: t("shell.info.terms") },
    { href: path("/chinh-sach-bao-mat"), label: t("shell.info.privacy") },
    { href: path("/lien-he"), label: t("shell.info.contact") },
  ];
  const columns = [
    { title: t("shell.nav.categories"), links: (storefront?.categories ?? []).map((c) => ({ href: `${path("/")}#danh-muc`, label: c.name, id: c.id })) },
    { title: t("shell.nav.collections"), links: (storefront?.collections ?? []).map((c) => ({ href: `${path("/")}#bo-suu-tap`, label: c.name, id: c.id })) },
    { title: t("shell.info"), links: info.map((link) => ({ ...link, id: link.href })) },
  ].filter((column) => column.links.length > 0);
  const services = [
    { title: t("shell.payment"), items: PAYMENTS.map((partner) => ({ ...partner, label: t(partner.label) })) },
    { title: t("shell.shipping"), items: CARRIERS },
  ];
  const footer = (
    <div className="grid grid-cols-2 gap-x-6 gap-y-8 text-xs sm:grid-cols-4 lg:grid-cols-7">
      <div className="col-span-2 flex flex-col gap-3 sm:col-span-4 lg:col-span-1">
        <Logo className="text-sm" title="Minibox" />
        <p className="max-w-xs leading-relaxed">{t("shell.footer.tagline")}</p>
        <ul className="flex flex-col gap-1.5">
          <li>
            {BUSINESS.ministryNotice ? (
              <a href={BUSINESS.ministryNotice.url} target="_blank" rel="noopener noreferrer" className="inline-flex">
                <Image
                  src={BUSINESS.ministryNotice.badge.src}
                  alt={t("shell.legal.notified")}
                  width={BUSINESS.ministryNotice.badge.width}
                  height={BUSINESS.ministryNotice.badge.height}
                  sizes="128px"
                  className="h-10 w-auto"
                />
              </a>
            ) : (
              // ponytail: nhãn chữ giữ chỗ tới khi online.gov.vn cấp biểu tượng (xem config/business.ts).
              <span className={legalBadge}>
                <SealCheckIcon aria-hidden weight="fill" />
                {t("shell.legal.notified")}
              </span>
            )}
          </li>
          <li>{t("shell.legal.license", { number: BUSINESS.license })}</li>
        </ul>
      </div>
      {columns.length > 0 && (
        <nav aria-label={t("shell.footer.links")} className="contents">
          {columns.map((column) => (
            <div key={column.title} className="flex min-w-0 flex-col gap-2">
              <h2 className={footerHeading}>{column.title}</h2>
              <ul className="flex flex-col">
                {column.links.slice(0, FOOTER_LINKS).map((link) => (
                  <li key={link.id}>
                    <Link href={link.href} className={footerLink}>
                      {link.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
      )}
      <nav aria-label={t("home.languages")} className="flex flex-col gap-2">
        <h2 className={footerHeading}>{t("home.languages")}</h2>
        <ul className="flex flex-col">
          {locales.map((l) => (
            <li key={l.code}>
              <Link href={localePath(l.code, "/")} hrefLang={l.code} lang={l.code} aria-current={l.code === locale ? "page" : undefined} className={footerLink}>
                {l.name}
              </Link>
            </li>
          ))}
        </ul>
      </nav>
      {services.map((service) => (
        <div key={service.title} className="flex flex-col gap-2">
          <h2 className={footerHeading}>{service.title}</h2>
          <ul className="flex flex-col gap-1.5">
            {service.items.map((item) => (
              <li
                key={item.name}
                title={item.label}
                className="chamfer-sm flex h-9 max-w-36 items-center justify-center gap-1.5 rounded-sm border border-border bg-brand-foreground px-2.5 font-semibold text-brand [&_svg]:size-4"
              >
                {item.logo ? (
                  <Image src={item.logo.src} alt={item.label} width={item.logo.width} height={item.logo.height} sizes="128px" className="h-7 w-auto max-w-full object-contain" />
                ) : (
                  <>
                    {item.mark && <span aria-hidden className="flex">{item.mark}</span>}
                    <span aria-hidden>{item.name}</span>
                    <span className="sr-only">{item.label}</span>
                  </>
                )}
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
  return (
    <ShopFrame
      locale={locale}
      locales={locales}
      theme={themeOf(jar.get(THEME_COOKIE)?.value)}
      currency={currencyOf(jar.get(CURRENCY_COOKIE)?.value)}
      signedIn={signedIn}
      nav={nav}
      headerNav={nav.slice(1, 4)}
      text={Object.fromEntries(Object.keys(STORE_TEXT).map((key) => [key, t(key as StoreTextKey)]))}
      footer={footer}
    >
      {children}
    </ShopFrame>
  );
};
