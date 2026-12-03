"use client";
import { translator } from "@minibox/api-clients";
import { AccountMenu, type BottomNavItem, HeaderSearch, RegionMenu, ShopShell, type ThemeMode, ThemeToggle, themeOptions } from "@minibox/ui";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { type ReactNode, useEffect, useState, useSyncExternalStore } from "react";
import { applyTheme, CURRENCIES, CURRENCY_COOKIE, currencyOf, FLAGS, LOCALE_COOKIE, remember, THEME_COOKIE, themeOf } from "@/lib/preferences";
import { localePath } from "@/lib/seo";
import type { StoreTextKey } from "@/lib/store-copy";

/** Thuộc tính của {@link ShopFrame}: chỉ dữ liệu tuần tự hoá được để Server Component truyền vào. */
export type ShopFrameProps = {
  /** Locale của trang. */
  locale: string;
  /** Các locale đang bật. */
  locales: { code: string; name: string }[];
  /** Mục điều hướng dưới (mobile); `signedInHref` là đích thay `href` khi khách đã đăng nhập. */
  nav: (BottomNavItem & { signedInHref?: string })[];
  /** Mục điều hướng trên header (từ tablet). */
  headerNav: BottomNavItem[];
  /** Chuỗi đã dịch của khung theo key `shell.*`/`home.*` (mẫu `{x}` thay ở client). */
  text: Partial<Record<StoreTextKey, string>>;
  /** Nội dung footer. */
  footer: ReactNode;
  /** Nội dung trang. */
  children: ReactNode;
};

/** Cookie chỉ đổi qua chính khung này (ghi kèm setState) nên không cần lắng nghe. */
const subscribeNothing = () => () => {};

/** Giá trị cookie `name` ở trình duyệt. */
const cookieValue = (name: string) => document.cookie.match(new RegExp(`(?:^|; )${name}=([^;]*)`))?.[1];

/**
 * Cầu client cho `ShopShell`: gắn `next/link`, ô tìm, nút giao diện, menu ngôn ngữ và tiền tệ (từ laptop) và menu tài khoản dạng
 * avatar (mọi cỡ; dưới laptop đây là chỗ đổi giao diện, ngôn ngữ, tiền tệ). Đổi ngôn ngữ chuyển sang cùng trang dưới tiền tố
 * `/<locale>` (một URL một ngôn ngữ, spec §6.6); giao diện và tiền tệ ghi cookie. HTML giống nhau với mọi khách (ISR): sau khi
 * hydrate mới đọc cookie giao diện, tiền tệ và hỏi `/api/session` để đổi menu tài khoản.
 *
 * @param props - {@link ShopFrameProps}.
 * @returns Khung trang shop.
 * @remarks ponytail: ô tìm gửi tới `/tim-kiem?q=` chưa có trang kết quả; tiền tệ mới chỉ ghi cookie (chưa có giá quy đổi).
 */
export const ShopFrame = ({ locale, locales, nav, headerNav, text, footer, children }: ShopFrameProps) => {
  const router = useRouter();
  const pathname = usePathname();
  // HTML dựng chung cho mọi khách (server: theo hệ thống, VND); trình duyệt đọc cookie khi hydrate, lựa chọn mới ghi đè.
  const savedTheme = useSyncExternalStore(subscribeNothing, () => themeOf(cookieValue(THEME_COOKIE)), () => "system" as ThemeMode);
  const savedCurrency = useSyncExternalStore(subscribeNothing, () => currencyOf(cookieValue(CURRENCY_COOKIE)), () => "VND");
  const [chosenTheme, setTheme] = useState<ThemeMode>();
  const [chosenCurrency, setCurrency] = useState<string>();
  const theme = chosenTheme ?? savedTheme;
  const currency = chosenCurrency ?? savedCurrency;
  const [signedIn, setSignedIn] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/session", { signal: controller.signal })
      .then((response) => (response.ok ? response.json() : null))
      .then((session: { status?: string } | null) => setSignedIn(session?.status === "signed_in"))
      .catch(() => undefined);
    return () => controller.abort();
  }, []);
  const t: (key: StoreTextKey, values?: Record<string, string | number>) => string = translator(text);
  const path = (href: string) => localePath(locale, href);
  const bare = locale === "vi" ? pathname : pathname.slice(locale.length + 1) || "/";
  const themeText = {
    modes: { light: t("shell.theme.light"), dark: t("shell.theme.dark"), system: t("shell.theme.system") },
    toggle: (current: string, next: string) => t("shell.theme.toggle", { current, next }),
  };
  const changeTheme = (mode: string) => {
    setTheme(mode as ThemeMode);
    applyTheme(mode as ThemeMode);
  };
  const changeLocale = (code: string) => {
    remember(LOCALE_COOKIE, code);
    router.push(localePath(code, bare) + window.location.search);
  };
  const changeCurrency = (code: string) => {
    setCurrency(code);
    remember(CURRENCY_COOKIE, code);
  };
  const localeChoice = { value: locale, options: locales.map((l) => ({ code: l.code, label: l.name, flag: FLAGS[l.code] })), onChange: changeLocale };
  const currencyChoice = {
    value: currency,
    options: CURRENCIES.map((c) => ({ value: c.value, label: t(`shell.currency.${c.value}`), hint: c.hint })),
    onChange: changeCurrency,
  };
  const logout = async () => {
    await fetch("/api/auth/logout", { method: "POST" }).catch(() => undefined);
    router.refresh();
  };
  return (
    <ShopShell
      nav={nav.map(({ signedInHref, ...item }) => ({ ...item, href: signedIn && signedInHref ? signedInHref : item.href }))}
      headerNav={headerNav}
      link={Link}
      homeHref={path("/")}
      cartHref={path("/gio-hang")}
      labels={{ skip: t("shell.skip"), navigation: t("shell.navigation"), home: t("shell.home"), cart: (count) => t("shell.cart", { count }) }}
      search={<HeaderSearch action={path("/tim-kiem")} label={t("shell.search")} placeholder={t("shell.search.placeholder")} closeLabel={t("shell.search.close")} />}
      tools={
        <>
          <ThemeToggle plain className="flex" value={theme} onChange={changeTheme} text={themeText} />
          <RegionMenu
            plain
            className="flex"
            locale={localeChoice}
            currency={currencyChoice}
            text={{ title: t("shell.region"), locale: t("home.languages"), timezone: "", currency: t("shell.currency"), currencyNote: t("shell.currency.note") }}
          />
        </>
      }
      account={
        <AccountMenu
          link={Link}
          label={signedIn ? t("shell.account.signedIn") : t("shell.account")}
          heading={t("shell.account.greeting")}
          items={
            signedIn
              ? [
                  { label: t("shell.account.profile"), href: path("/tai-khoan") },
                  { label: t("shell.account.logout"), onSelect: () => void logout(), tone: "danger" },
                ]
              : [
                  { label: t("shell.account.login"), href: path("/login") },
                  { label: t("shell.account.register"), href: path("/register") },
                ]
          }
          preferences={[
            { label: t("shell.theme"), choice: { value: theme, options: themeOptions(themeText), onChange: changeTheme } },
            { label: t("home.languages"), choice: { ...localeChoice, options: localeChoice.options.map((o) => ({ value: o.code, label: o.label, hint: o.code.toUpperCase(), icon: o.flag })) } },
            { label: t("shell.currency"), choice: currencyChoice },
          ]}
        />
      }
      footer={footer}
    >
      {children}
    </ShopShell>
  );
};
