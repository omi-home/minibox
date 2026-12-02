"use client";
import { Alert, Box, BrandScene, Button, CubeLoader, Input, Logo, PasswordInput, RegionMenu, type ThemeMode, ThemeToggle } from "@minibox/ui";
import GB from "country-flag-icons/react/3x2/GB";
import VN from "country-flag-icons/react/3x2/VN";
import Image from "next/image";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { type FormEvent, type ReactNode, useEffect, useRef, useState, useSyncExternalStore } from "react";
import type { SocialProvider } from "@/lib/bff";
import { type AuthTextKey, pathFor, useAuthText } from "./auth-text";
import { PERK_COUNT, PrintProvider, PrintStage, useFlyOut, usePrint } from "./print-box";

// Cùng tên cookie với lib/i18n.ts (file đó chỉ chạy ở server).
const THEME_COOKIE = "minibox_theme";
const LOCALE_COOKIE = "minibox_locale";

/** Khoá sessionStorage giữ email vừa đăng ký để điền sẵn ở trang xác minh (không đưa email lên URL). */
const VERIFY_EMAIL = "minibox_verify_email";

const postJson = async <T = Record<string, unknown>,>(action: string, body: Record<string, unknown> = {}) => {
  try {
    const res = await fetch(`/api/auth/${action}`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
    const data = (res.status === 204 ? {} : await res.json().catch(() => ({}))) as T & { code?: string };
    return { ok: res.ok, data };
  } catch {
    return { ok: false, data: { code: "unknown" } as T & { code?: string } };
  }
};

/** Xoá `?token=` khỏi URL ngay khi trang mở (247.9, 247.15): token không nằm lại trong lịch sử trình duyệt. */
const useStripToken = () => {
  useEffect(() => {
    const url = new URL(window.location.href);
    if (!url.searchParams.has("token")) return;
    url.searchParams.delete("token");
    window.history.replaceState(null, "", url.pathname + url.search);
  }, []);
};

const noop = () => () => {};

/**
 * Gửi form tới BFF, giữ trạng thái bận và lỗi đã dịch. `ready` sai khi chưa hydrate: nút gửi bị khoá để form không gửi kiểu
 * mặc định của trình duyệt.
 */
const useSubmit = (handler: (form: FormData) => Promise<string | undefined>) => {
  const t = useAuthText();
  const hydrated = useSyncExternalStore(noop, () => true, () => false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    const code = await handler(new FormData(e.currentTarget));
    setBusy(false);
    if (code !== undefined) setError(t.error(code));
  };
  return { busy, ready: hydrated, error, submit };
};

/** Nhãn đã dịch cho nút hiện/ẩn mật khẩu. */
const useEye = () => {
  const t = useAuthText();
  return { showLabel: t("auth.password.show"), hideLabel: t("auth.password.hide") };
};

const TextLink = ({ href, children }: { href: string; children: ReactNode }) => {
  const t = useAuthText();
  return (
    <Link href={t.path(href)} className="inline-flex min-h-11 items-center font-medium text-primary underline-offset-4 hover:underline">
      {children}
    </Link>
  );
};

/** Dòng gợi ý chuyển màn (ví dụ "Chưa có tài khoản? Tạo tài khoản"). */
const Switch = ({ question, href, label }: { question: AuthTextKey; href: string; label: AuthTextKey }) => {
  const t = useAuthText();
  return (
    <p className="text-center text-sm text-muted">
      {t(question)} <TextLink href={href}>{t(label)}</TextLink>
    </p>
  );
};

/** Vạch ngăn "hoặc" giữa hai cách làm. */
const Or = () => {
  const t = useAuthText();
  return (
    <div className="flex items-center gap-3 text-xs text-muted" aria-hidden>
      <span className="h-px flex-1 bg-border" />
      {t("auth.social.or")}
      <span className="h-px flex-1 bg-border" />
    </div>
  );
};

/**
 * Nút "Tiếp tục với Google/Facebook" dưới form chính (nút phụ, spec §3.3): link thường tới BFF bắt đầu OAuth2 + PKCE, kèm locale để
 * quay về đúng ngôn ngữ. Không hiện gì khi chưa bật provider nào.
 */
const SocialButtons = ({ social = [] }: { social?: SocialProvider[] }) => {
  const t = useAuthText();
  if (social.length === 0) return null;
  return (
    <div className="space-y-3">
      <Or />
      <div className="grid gap-2">
        {social.map((p) => {
          return (
            <Button key={p} asChild variant="secondary" className="w-full">
              <a href={`/api/auth/oauth/${p}?locale=${encodeURIComponent(t.locale)}`}>
                {/* Logo chính thức của provider (asset thương hiệu giữ nguyên màu gốc, không theo token giao diện). */}
                <Image src={`/brand/${p}.svg`} alt="" width={20} height={20} className="size-5 shrink-0" />
                {t(`auth.social.${p}`)}
              </a>
            </Button>
          );
        })}
      </div>
    </div>
  );
};

const readRedirectError = () => new URLSearchParams(window.location.search).get("error");

/** Lỗi BFF gắn vào `?error=` khi chuyển về từ provider, đã dịch; `clear` xoá tham số khỏi URL (khi khách thử lại) để lỗi cũ biến mất. */
const useRedirectError = () => {
  const t = useAuthText();
  const code = useSyncExternalStore(noop, readRedirectError, () => null);
  const clear = () => {
    const url = new URL(window.location.href);
    if (!url.searchParams.has("error")) return;
    url.searchParams.delete("error");
    window.history.replaceState(null, "", url.pathname + url.search);
  };
  return { error: code ? t.error(code) : undefined, clear };
};

/** Lựa chọn hiển thị đọc ở server: giao diện từ cookie, các ngôn ngữ đang bật. */
export type AuthPreferences = { theme: ThemeMode; locales: { code: string; name: string }[] };

const FLAGS: Record<string, ReactNode> = { vi: <VN title="" />, en: <GB title="" /> };

const remember = (name: string, value: string) => {
  document.cookie = `${name}=${value}; Path=/; Max-Age=31536000; SameSite=Lax`;
};

/**
 * Nút đổi giao diện và chọn ngôn ngữ ở góc màn xác thực. Đổi ngôn ngữ chuyển sang cùng trang dưới tiền tố `/<locale>` (một URL
 * một ngôn ngữ, spec §6.6) và ghi cookie gợi ý.
 */
const AuthToolbar = ({ theme: initialTheme, locales }: AuthPreferences) => {
  const t = useAuthText();
  const router = useRouter();
  const pathname = usePathname();
  const [theme, setTheme] = useState(initialTheme);
  const bare = t.locale === "vi" ? pathname : pathname.slice(t.locale.length + 1) || "/";
  return (
    <div className="flex items-center gap-1 rounded-lg border border-border bg-surface/90 p-1 shadow-box-1 backdrop-blur-sm">
      <ThemeToggle
        plain
        className="flex size-11"
        value={theme}
        onChange={(mode) => {
          setTheme(mode);
          remember(THEME_COOKIE, mode);
          if (mode === "system") delete document.documentElement.dataset.theme;
          else document.documentElement.dataset.theme = mode;
        }}
      />
      <RegionMenu
        plain
        className="flex h-11"
        locale={{
          value: t.locale,
          options: locales.map((l) => ({ code: l.code, label: l.name, flag: FLAGS[l.code] })),
          onChange: (code) => {
            remember(LOCALE_COOKIE, code);
            router.push(pathFor(code, bare) + window.location.search);
          },
        }}
      />
    </div>
  );
};

/** Sân khấu của một trang: tiêu đề, câu dẫn; `perks` là số ưu đãi mở khoá ban đầu (`undefined` = không hiện ưu đãi). */
export type AuthStage = { title: AuthTextKey; lead: AuthTextKey; perks?: number };

type AuthCardProps = { title: AuthTextKey; description: AuthTextKey; stage: AuthStage; preferences: AuthPreferences; children: ReactNode };

/** Bố cục bên trong {@link PrintProvider}: chạy mở màn (hộp in, mở nắp, các phần bay vào thẻ). */
const AuthLayout = ({ title, description, stage, preferences, children }: AuthCardProps) => {
  const t = useAuthText();
  const root = useRef<HTMLDivElement>(null);
  useFlyOut(root);
  return (
    // overflow-x-clip: vòng ưu đãi của sân khấu (mobile) lấn mép phải vài px, bản build làm trang cuộn ngang (#636).
    <div ref={root} className="intro relative grid min-h-dvh overflow-x-clip lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <BrandScene />
      <div className="absolute top-4 right-4 z-sticky sm:top-6 sm:right-6">
        <AuthToolbar {...preferences} />
      </div>
      <PrintStage title={stage.title} lead={stage.lead} />
      <main className="relative flex flex-col items-center justify-center px-4 pt-4 pb-10 sm:px-8 lg:pt-20">

        <Box depth={2} className="w-full max-w-md animate-rise space-y-7 p-6 sm:p-8" data-fly-card>
          <Link href={t.path("/")} className="inline-flex rounded-box text-2xl">
            <Logo title={t("auth.home")} />
          </Link>
          <header className="space-y-1.5">
            <h1 className="font-display text-2xl font-bold tracking-tight">{t(title)}</h1>
            <p className="text-sm text-muted">{t(description)}</p>
          </header>
          {children}
        </Box>
      </main>
    </div>
  );
};

/**
 * Khung màn xác thực của khách: cảnh nền rừng thông; từ 1024px bên trái là sân khấu "hộp Minibox của bạn". Mở màn: hộp in từng
 * lớp, nắp từ từ mở, rồi tiêu đề, ưu đãi, ô nhập, nút bay từ miệng hộp vào thẻ form. Mobile một cột, hộp nhỏ cạnh logo.
 *
 * @param props - `title`, `description` là key chuỗi tiêu đề (h1) và câu dẫn; `stage` là sân khấu và ưu đãi ban đầu;
 * `preferences` cho nút giao diện/ngôn ngữ; `children` là form.
 * @returns Trang xác thực.
 */
export const AuthCard = (props: AuthCardProps) => (
  <PrintProvider unlocked={props.stage.perks}>
    <AuthLayout {...props} />
  </PrintProvider>
);

/**
 * Form đăng ký tài khoản khách: email, tên đăng nhập (không bắt buộc), mật khẩu; xong thì sang trang nhập mã xác minh. Bên dưới là
 * nút đăng ký nhanh bằng Google/Facebook đang bật.
 *
 * @param props - `social` là các provider đăng nhập xã hội đang bật.
 * @returns Form đăng ký.
 */
export const RegisterForm = ({ social }: { social?: SocialProvider[] }) => {
  const t = useAuthText();
  const eye = useEye();
  const router = useRouter();
  const print = usePrint();
  // Mỗi bước điền mở khoá một ưu đãi: email hợp lệ, mật khẩu 6 ký tự, đủ 10 ký tự; ưu đãi cuối (Minixu) mở khi tạo tài khoản.
  const track = (e: FormEvent<HTMLFormElement>) => {
    const f = e.currentTarget.elements as unknown as Record<"email" | "password", HTMLInputElement>;
    const n = Number(!!f.email.value && f.email.validity.valid) + Number(f.password.value.length >= 6) + Number(f.password.value.length >= 10);
    if (n !== print.state.unlocked) print.set({ unlocked: n });
  };
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    const email = String(form.get("email") ?? "").trim();
    const { ok, data } = await postJson("register", { email, username: form.get("username"), password: form.get("password") });
    if (!ok) return data.code;
    try {
      sessionStorage.setItem(VERIFY_EMAIL, email);
    } catch {
      // Trình duyệt chặn storage: khách tự nhập lại email ở trang xác minh.
    }
    print.set({ unlocked: PERK_COUNT });
    // Cho khách thấy ưu đãi cuối mở khoá (giảm chuyển động thì đi ngay).
    if (!matchMedia("(prefers-reduced-motion: reduce)").matches) await new Promise((r) => setTimeout(r, 700));
    router.push(t.path("/verify-email"));
  });
  return (
    <div className="space-y-6" data-fly-group>
      <form method="post" onSubmit={submit} onInput={track} className="space-y-5">
        <Input label={t("auth.register.email")} name="email" type="email" autoComplete="email" autoFocus required />
        <Input label={t("auth.register.username")} name="username" autoComplete="username" hint={t("auth.register.usernameHint")} minLength={3} maxLength={50} />
        <PasswordInput
          {...eye}
          label={t("auth.register.password")}
          name="password"
          autoComplete="new-password"
          hint={t("auth.register.passwordHint")}
          minLength={10}
          maxLength={128}
          required
          error={error}
        />
        <Button type="submit" loading={busy} disabled={!ready} className="w-full">
          {t("auth.register.submit")}
        </Button>
      </form>
      <SocialButtons social={social} />
      <Switch question="auth.register.haveAccount" href="/login" label="auth.register.login" />
    </div>
  );
};

/**
 * Form đăng nhập bằng email/tên đăng nhập và mật khẩu; tài khoản đã bật MFA thì sang bước nhập mã. Bên dưới là nút Google/Facebook
 * đang bật; lỗi khi chuyển về từ provider hiện ở đầu form.
 *
 * @param props - `social` là các provider đăng nhập xã hội đang bật.
 * @returns Form đăng nhập.
 */
export const LoginForm = ({ social }: { social?: SocialProvider[] }) => {
  const t = useAuthText();
  const eye = useEye();
  const router = useRouter();
  const redirect = useRedirectError();
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    redirect.clear();
    const { ok, data } = await postJson<{ mfaRequired?: boolean }>("login", { identifier: form.get("identifier"), password: form.get("password") });
    if (!ok) return data.code;
    router.replace(t.path(data.mfaRequired ? "/login/mfa" : "/"));
    router.refresh();
  });
  return (
    <div className="space-y-6" data-fly-group>
      {redirect.error && <Alert tone="danger" title={redirect.error} />}
      <form method="post" onSubmit={submit} className="space-y-5">
        <Input label={t("auth.login.identifier")} name="identifier" autoComplete="username" autoFocus required />
        <div className="space-y-1">
          <PasswordInput {...eye} label={t("auth.login.password")} name="password" autoComplete="current-password" required error={error} />
          <div className="flex justify-end text-sm">
            <TextLink href="/forgot-password">{t("auth.login.forgot")}</TextLink>
          </div>
        </div>
        <Button type="submit" loading={busy} disabled={!ready} className="w-full">
          {t("auth.login.submit")}
        </Button>
      </form>
      <SocialButtons social={social} />
      <Switch question="auth.login.noAccount" href="/register" label="auth.login.register" />
    </div>
  );
};

/**
 * Bước hai khi đăng nhập tài khoản đã bật MFA: nhập mã TOTP hoặc mã khôi phục.
 *
 * @returns Form nhập mã.
 */
export const MfaForm = () => {
  const t = useAuthText();
  const router = useRouter();
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    const { ok, data } = await postJson("mfa", { code: form.get("code") });
    if (!ok) return data.code;
    router.replace(t.path("/"));
    router.refresh();
  });
  return (
    <div className="space-y-6" data-fly-group>
      <form method="post" onSubmit={submit} className="space-y-5">
        <Input
          label={t("auth.mfa.code")}
          name="code"
          hint={t("auth.mfa.codeHint")}
          autoComplete="one-time-code"
          placeholder="000000"
          autoFocus
          required
          error={error}
          className="h-14 text-center font-mono text-2xl tracking-[0.3em] placeholder:text-muted/50"
        />
        <Button type="submit" loading={busy} disabled={!ready} className="w-full">
          {t("auth.mfa.submit")}
        </Button>
      </form>
      <p className="text-center text-sm">
        <TextLink href="/login">{t("auth.mfa.back")}</TextLink>
      </p>
    </div>
  );
};

/**
 * Liên kết Google/Facebook khi email provider trả về đã có tài khoản (spec §3.3, không tự gộp): khách chứng minh là chủ tài khoản
 * bằng cách đăng nhập tài khoản đó (BFF tự liên kết sau khi đăng nhập đủ, kể cả bước MFA), hoặc nhập mã gửi tới email của tài khoản.
 * Link token chỉ nằm trong cookie mã hóa của BFF.
 *
 * @returns Nội dung trang liên kết.
 */
export const LinkForm = () => {
  const t = useAuthText();
  const eye = useEye();
  const router = useRouter();
  const go = (mfaRequired?: boolean) => {
    router.replace(t.path(mfaRequired ? "/login/mfa" : "/"));
    router.refresh();
  };
  const login = useSubmit(async (form) => {
    const { ok, data } = await postJson<{ mfaRequired?: boolean }>("login", { identifier: form.get("identifier"), password: form.get("password") });
    if (!ok) return data.code;
    go(data.mfaRequired);
  });
  const verify = useSubmit(async (form) => {
    const { ok, data } = await postJson<{ mfaRequired?: boolean }>("link-verify", { code: form.get("code") });
    if (!ok) return data.code;
    go(data.mfaRequired);
  });
  const [sent, setSent] = useState<"busy" | "sent" | string>();
  const send = async () => {
    setSent("busy");
    const { ok, data } = await postJson("link-code");
    setSent(ok ? "sent" : t.error(data.code));
  };
  const codeSent = sent === "sent";
  return (
    <div className="space-y-6" data-fly-group>
      <form method="post" onSubmit={login.submit} className="space-y-5">
        <Input label={t("auth.login.identifier")} name="identifier" autoComplete="username" autoFocus required />
        <div className="space-y-1">
          <PasswordInput {...eye} label={t("auth.login.password")} name="password" autoComplete="current-password" required error={login.error} />
          <div className="flex justify-end text-sm">
            <TextLink href="/forgot-password">{t("auth.login.forgot")}</TextLink>
          </div>
        </div>
        <Button type="submit" loading={login.busy} disabled={!login.ready} className="w-full">
          {t("auth.link.login")}
        </Button>
      </form>
      <Or />
      {codeSent ? (
        <form method="post" onSubmit={verify.submit} className="space-y-5">
          <Alert tone="success" title={t("auth.link.codeSent")} />
          <Input
            label={t("auth.link.code")}
            name="code"
            inputMode="numeric"
            autoComplete="one-time-code"
            placeholder="000000"
            maxLength={6}
            pattern="[0-9]{6}"
            autoFocus
            required
            error={verify.error}
            className="h-14 text-center font-mono text-2xl tracking-[0.3em] placeholder:text-muted/50"
          />
          <Button type="submit" variant="secondary" loading={verify.busy} disabled={!verify.ready} className="w-full">
            {t("auth.link.verify")}
          </Button>
          <div className="text-center">
            <Button variant="ghost" onClick={send}>
              {t("auth.link.resend")}
            </Button>
          </div>
        </form>
      ) : (
        <div className="space-y-2">
          <Button variant="secondary" loading={sent === "busy"} onClick={send} className="w-full">
            {t("auth.link.sendCode")}
          </Button>
          {sent && sent !== "busy" && <Alert tone="danger" title={sent} />}
        </div>
      )}
      <p className="text-center text-sm">
        <TextLink href="/login">{t("auth.link.cancel")}</TextLink>
      </p>
    </div>
  );
};

/** Báo xong việc kèm nút đi tiếp (nút chính duy nhất của màn). */
const Done = ({ title, hint, href, label, tone = "success" }: { title: AuthTextKey; hint: AuthTextKey; href: string; label: AuthTextKey; tone?: "success" | "warning" }) => {
  const t = useAuthText();
  return (
    <div className="space-y-6" data-fly-group>
      <Alert tone={tone} title={t(title)}>
        {t(hint)}
      </Alert>
      <Button asChild className="w-full">
        <Link href={t.path(href)}>{t(label)}</Link>
      </Button>
    </div>
  );
};

/**
 * Xác minh email: mở từ link trong email (`?token=`) thì tự xác minh; không thì nhập email + mã 6 số, có nút gửi lại mã.
 *
 * @param props - `token` lấy từ `?token=` của link (server đọc), không có khi khách tự mở trang.
 * @returns Nội dung trang xác minh.
 */
export const VerifyEmailForm = ({ token }: { token?: string }) => {
  const t = useAuthText();
  const print = usePrint();
  useStripToken();
  const emailRef = useRef<HTMLInputElement>(null);
  const [done, setDoneState] = useState(false);
  // Xác minh xong = mở nắp hộp, quyền lợi tài khoản bay ra.
  const setDone = (value: boolean) => {
    setDoneState(value);
    if (value) print.set({ unlocked: PERK_COUNT });
  };
  const [linkError, setLinkError] = useState<string>();
  const [resent, setResent] = useState<"busy" | "sent" | string>();
  useEffect(() => {
    try {
      if (emailRef.current && !emailRef.current.value) emailRef.current.value = sessionStorage.getItem(VERIFY_EMAIL) ?? "";
    } catch {
      // Không có storage: để trống cho khách nhập.
    }
  }, [linkError]);
  useEffect(() => {
    if (!token) return;
    void postJson("verify-email", { token }).then(({ ok, data }) => (ok ? setDone(true) : setLinkError(t.error(data.code))));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- chỉ gửi một lần cho token của link
  }, [token]);
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    const { ok, data } = await postJson("verify-email", { email: form.get("email"), code: form.get("code") });
    if (!ok) return data.code;
    setDone(true);
  });
  const resend = async () => {
    const email = emailRef.current?.value.trim();
    if (!email) return emailRef.current?.reportValidity();
    setResent("busy");
    const { ok, data } = await postJson("resend-email", { email });
    setResent(ok ? "sent" : t.error(data.code));
  };

  if (done) return <Done title="auth.verify.done" hint="auth.verify.doneHint" href="/login" label="auth.verify.login" />;
  if (token && !linkError)
    return (
      <div role="status" className="flex items-center gap-3 text-sm text-muted">
        <CubeLoader />
        {t("auth.verify.checking")}
      </div>
    );
  return (
    <div className="space-y-6" data-fly-group>
      {linkError && <Alert tone="danger" title={linkError} />}
      <form method="post" onSubmit={submit} className="space-y-5">
        <Input ref={emailRef} label={t("auth.verify.email")} name="email" type="email" autoComplete="email" required />
        <Input
          label={t("auth.verify.code")}
          name="code"
          inputMode="numeric"
          autoComplete="one-time-code"
          placeholder="000000"
          maxLength={6}
          pattern="[0-9]{6}"
          autoFocus
          required
          error={error}
          className="h-14 text-center font-mono text-2xl tracking-[0.3em] placeholder:text-muted/50"
        />
        <Button type="submit" loading={busy} disabled={!ready} className="w-full">
          {t("auth.verify.submit")}
        </Button>
      </form>
      <div className="space-y-2 text-center">
        <Button variant="ghost" loading={resent === "busy"} onClick={resend}>
          {t("auth.verify.resend")}
        </Button>
        {resent && resent !== "busy" && (
          <p role="status" className="text-sm text-muted">
            {resent === "sent" ? t("auth.verify.resent") : resent}
          </p>
        )}
      </div>
    </div>
  );
};

/**
 * Quên mật khẩu: nhập email, luôn báo "đã gửi" (không tiết lộ email có tài khoản hay không).
 *
 * @returns Form quên mật khẩu.
 */
export const ForgotPasswordForm = () => {
  const t = useAuthText();
  const [sent, setSent] = useState(false);
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    const { ok, data } = await postJson("forgot-password", { email: form.get("email") });
    if (!ok) return data.code;
    setSent(true);
  });
  if (sent) return <Done title="auth.forgot.sent" hint="auth.forgot.sentHint" href="/login" label="auth.forgot.back" />;
  return (
    <div className="space-y-6" data-fly-group>
      <form method="post" onSubmit={submit} className="space-y-5">
        <Input label={t("auth.forgot.email")} name="email" type="email" autoComplete="email" autoFocus required error={error} />
        <Button type="submit" loading={busy} disabled={!ready} className="w-full">
          {t("auth.forgot.submit")}
        </Button>
      </form>
      <p className="text-center text-sm">
        <TextLink href="/login">{t("auth.forgot.back")}</TextLink>
      </p>
    </div>
  );
};

/**
 * Đặt mật khẩu mới bằng token của link trong email (token được xoá khỏi URL ngay khi mở trang).
 *
 * @param props - `token` lấy từ `?token=` của link (server đọc).
 * @returns Form đặt mật khẩu mới, hoặc thông báo khi link thiếu token.
 */
export const ResetPasswordForm = ({ token }: { token?: string }) => {
  const t = useAuthText();
  const eye = useEye();
  useStripToken();
  const [done, setDone] = useState(false);
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    const { ok, data } = await postJson("reset-password", { token, password: form.get("password") });
    if (!ok) return data.code;
    setDone(true);
  });
  if (done) return <Done title="auth.reset.done" hint="auth.reset.doneHint" href="/login" label="auth.login.submit" />;
  if (!token) return <Done title="auth.reset.missing" hint="auth.reset.missingHint" href="/forgot-password" label="auth.reset.again" tone="warning" />;
  return (
    <form method="post" onSubmit={submit} className="space-y-5">
      <PasswordInput
        {...eye}
        label={t("auth.reset.password")}
        name="password"
        autoComplete="new-password"
        hint={t("auth.register.passwordHint")}
        minLength={10}
        maxLength={128}
        autoFocus
        required
        error={error}
      />
      <Button type="submit" loading={busy} disabled={!ready} className="w-full">
        {t("auth.reset.submit")}
      </Button>
    </form>
  );
};
