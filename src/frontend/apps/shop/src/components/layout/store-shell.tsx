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

/**
 * Hãng giao hàng Minibox dùng (BRD §9: Minibox chọn hãng theo khả dụng); tên thương hiệu không dịch.
 *
 * @remarks Thêm SPX khi tài khoản được cấp quyền (OPEN-05).
 */
const CARRIERS = ["GHN", "GHTK"];

const footerLink = "inline-flex min-h-11 items-center rounded-box text-foreground underline-offset-4 hover:underline sm:min-h-0 sm:py-1";

/**
 * Khung trang cửa hàng cho khách: `ShopShell` của design system với chuỗi theo locale; header có tìm kiếm, giao diện, ngôn ngữ,
 * tiền tệ, giỏ, avatar tài khoản (xem {@link ShopFrame}); 4 mục điều hướng dưới trên mobile (header từ tablet bỏ Trang chủ vì logo đã dẫn về,
 * và Tài khoản vì đã có avatar); footer gồm danh mục, bộ sưu tập, thông tin, chuyển ngôn ngữ
 * và hàng phương thức thanh toán, hãng vận chuyển.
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
    {
      title: t("shell.payment"),
      items: [
        { label: t("shell.payment.vietqr"), icon: <QrCodeIcon /> },
        { label: t("shell.payment.cod"), icon: <HandCoinsIcon /> },
      ],
    },
    { title: t("shell.shipping"), items: CARRIERS.map((label) => ({ label, icon: <TruckIcon /> })) },
  ];
  const footer = (
    <>
      <div className="grid gap-8 sm:grid-cols-3 lg:grid-cols-5">
        <div className="flex flex-col gap-3">
          <Logo className="text-base" title="Minibox" />
          <p className="max-w-xs">{t("shell.footer.tagline")}</p>
        </div>
        {columns.length > 0 && (
          <nav aria-label={t("shell.footer.links")} className="contents">
            {columns.map((column) => (
              <div key={column.title} className="flex flex-col gap-2">
                <h2 className="font-display text-sm font-semibold text-foreground">{column.title}</h2>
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
          <h2 className="font-display text-sm font-semibold text-foreground">{t("home.languages")}</h2>
          <ul className="flex flex-wrap gap-x-4 sm:flex-col">
            {locales.map((l) => (
              <li key={l.code}>
                <Link href={localePath(l.code, "/")} hrefLang={l.code} lang={l.code} aria-current={l.code === locale ? "page" : undefined} className={footerLink}>
                  {l.name}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
      </div>
      <div className="mt-8 flex flex-col gap-5 border-t border-border pt-6 sm:flex-row sm:gap-10">
        {services.map((service) => (
          <div key={service.title} className="flex flex-col gap-2">
            <h2 className="font-display text-sm font-semibold text-foreground">{service.title}</h2>
            <ul className="flex flex-wrap gap-2">
              {service.items.map((item) => (
                <li
                  key={item.label}
                  className="chamfer-sm flex h-8 items-center gap-1.5 rounded-sm border border-border bg-surface px-2.5 text-xs font-medium text-foreground [&_svg]:size-4 [&_svg]:text-muted"
                >
                  <span aria-hidden>{item.icon}</span>
                  {item.label}
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>
    </>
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
