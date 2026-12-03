import { CubeIcon, HandCoinsIcon, HouseIcon, NewspaperIcon, QrCodeIcon, SquaresFourIcon, TruckIcon, UserIcon } from "@phosphor-icons/react/ssr";
import { Logo } from "@minibox/ui";
import { cookies } from "next/headers";
import Link from "next/link";
import type { ReactNode } from "react";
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

/** Một ô đối tác ở footer: `logo` là file trong `public/brand/partners/` (vắng thì hiện tên + icon), `label` là tên đầy đủ đọc được. */
type Partner = { name: string; label: string; logo?: string; icon?: ReactNode };

/**
 * Phương thức thanh toán (BRD §8: chuyển khoản VietQR, COD); `label` là key chuỗi.
 *
 * @remarks ponytail: chưa có file logo chính thức của VietQR; gắn `logo` khi có file trong `public/brand/partners/`.
 */
const PAYMENTS: (Omit<Partner, "label"> & { label: StoreTextKey })[] = [
  { name: "VietQR", label: "shell.payment.vietqr", icon: <QrCodeIcon /> },
  { name: "COD", label: "shell.payment.cod", icon: <HandCoinsIcon /> },
];

/**
 * Hãng giao hàng Minibox dùng (BRD §9: Minibox chọn hãng theo khả dụng); tên thương hiệu không dịch.
 *
 * @remarks Thêm SPX khi tài khoản được cấp quyền (OPEN-05). ponytail: chưa có file logo chính thức; gắn `logo` khi có.
 */
const CARRIERS: Partner[] = [
  { name: "GHN", label: "Giao Hàng Nhanh", icon: <TruckIcon /> },
  { name: "GHTK", label: "Giao Hàng Tiết Kiệm", icon: <TruckIcon /> },
];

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
          <ul className="grid grid-cols-2 gap-1.5">
            {service.items.map((item) => (
              <li
                key={item.name}
                title={item.label}
                className="chamfer-sm flex h-8 items-center justify-center gap-1 rounded-sm border border-border bg-brand-foreground px-1.5 font-semibold text-brand [&_svg]:size-3.5"
              >
                {item.logo ? (
                  // eslint-disable-next-line @next/next/no-img-element -- logo SVG nhỏ, không cần tối ưu ảnh.
                  <img src={item.logo} alt={item.label} className="max-h-5 max-w-full object-contain" />
                ) : (
                  <>
                    {item.icon && <span aria-hidden>{item.icon}</span>}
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
