"use client";
import { Alert, Box, BrandScene, Button, CubeLoader, Input, Logo } from "@minibox/ui";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, type ReactNode, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { type AuthTextKey, useAuthText } from "./auth-text";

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

const TextLink = ({ href, children }: { href: string; children: ReactNode }) => (
  <Link href={href} className="inline-flex min-h-11 items-center font-medium text-primary underline-offset-4 hover:underline">
    {children}
  </Link>
);

/** Dòng gợi ý chuyển màn (ví dụ "Chưa có tài khoản? Tạo tài khoản"). */
const Switch = ({ question, href, label }: { question: AuthTextKey; href: string; label: AuthTextKey }) => {
  const t = useAuthText();
  return (
    <p className="text-center text-sm text-muted">
      {t(question)} <TextLink href={href}>{t(label)}</TextLink>
    </p>
  );
};

/**
 * Khung màn xác thực của khách: cảnh nền rừng thông, thẻ bề mặt ở giữa (chữ không nằm trực tiếp trên cảnh), logo về trang chủ.
 *
 * @param props - `title`, `description` là key chuỗi của tiêu đề (h1) và câu dẫn; `children` là nội dung.
 * @returns Trang xác thực.
 */
export const AuthCard = ({ title, description, children }: { title: AuthTextKey; description: AuthTextKey; children: ReactNode }) => {
  const t = useAuthText();
  return (
    <div className="relative flex min-h-dvh flex-col items-center justify-center px-4 py-10 sm:px-8">
      <BrandScene />
      <Box depth={2} className="relative w-full max-w-md animate-rise space-y-7 p-6 sm:p-8">
        <Link href="/" className="inline-flex rounded-box text-2xl">
          <Logo title={t("auth.home")} />
        </Link>
        <header className="space-y-1.5">
          <h1 className="font-display text-2xl font-bold tracking-tight">{t(title)}</h1>
          <p className="text-sm text-muted">{t(description)}</p>
        </header>
        {children}
      </Box>
    </div>
  );
};

/**
 * Form đăng ký tài khoản khách: email, tên đăng nhập (không bắt buộc), mật khẩu; xong thì sang trang nhập mã xác minh.
 *
 * @returns Form đăng ký.
 */
export const RegisterForm = () => {
  const t = useAuthText();
  const router = useRouter();
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    const email = String(form.get("email") ?? "").trim();
    const { ok, data } = await postJson("register", { email, username: form.get("username"), password: form.get("password") });
    if (!ok) return data.code;
    try {
      sessionStorage.setItem(VERIFY_EMAIL, email);
    } catch {
      // Trình duyệt chặn storage: khách tự nhập lại email ở trang xác minh.
    }
    router.push("/xac-minh-email");
  });
  return (
    <div className="space-y-6">
      <form method="post" onSubmit={submit} className="space-y-5">
        <Input label={t("auth.register.email")} name="email" type="email" autoComplete="email" autoFocus required />
        <Input label={t("auth.register.username")} name="username" autoComplete="username" hint={t("auth.register.usernameHint")} minLength={3} maxLength={50} />
        <Input
          label={t("auth.register.password")}
          name="password"
          type="password"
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
      <Switch question="auth.register.haveAccount" href="/dang-nhap" label="auth.register.login" />
    </div>
  );
};

/**
 * Form đăng nhập bằng email/tên đăng nhập và mật khẩu; tài khoản đã bật MFA thì sang bước nhập mã.
 *
 * @returns Form đăng nhập.
 */
export const LoginForm = () => {
  const t = useAuthText();
  const router = useRouter();
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    const { ok, data } = await postJson<{ mfaRequired?: boolean }>("login", { identifier: form.get("identifier"), password: form.get("password") });
    if (!ok) return data.code;
    router.replace(data.mfaRequired ? "/dang-nhap/xac-thuc" : "/");
    router.refresh();
  });
  return (
    <div className="space-y-6">
      <form method="post" onSubmit={submit} className="space-y-5">
        <Input label={t("auth.login.identifier")} name="identifier" autoComplete="username" autoFocus required />
        <div className="space-y-1">
          <Input label={t("auth.login.password")} name="password" type="password" autoComplete="current-password" required error={error} />
          <div className="flex justify-end text-sm">
            <TextLink href="/quen-mat-khau">{t("auth.login.forgot")}</TextLink>
          </div>
        </div>
        <Button type="submit" loading={busy} disabled={!ready} className="w-full">
          {t("auth.login.submit")}
        </Button>
      </form>
      <Switch question="auth.login.noAccount" href="/dang-ky" label="auth.login.register" />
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
    router.replace("/");
    router.refresh();
  });
  return (
    <div className="space-y-6">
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
        <TextLink href="/dang-nhap">{t("auth.mfa.back")}</TextLink>
      </p>
    </div>
  );
};

/** Báo xong việc kèm nút đi tiếp (nút chính duy nhất của màn). */
const Done = ({ title, hint, href, label, tone = "success" }: { title: AuthTextKey; hint: AuthTextKey; href: string; label: AuthTextKey; tone?: "success" | "warning" }) => {
  const t = useAuthText();
  return (
    <div className="space-y-6">
      <Alert tone={tone} title={t(title)}>
        {t(hint)}
      </Alert>
      <Button asChild className="w-full">
        <Link href={href}>{t(label)}</Link>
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
  useStripToken();
  const emailRef = useRef<HTMLInputElement>(null);
  const [done, setDone] = useState(false);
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

  if (done) return <Done title="auth.verify.done" hint="auth.verify.doneHint" href="/dang-nhap" label="auth.verify.login" />;
  if (token && !linkError)
    return (
      <div role="status" className="flex items-center gap-3 text-sm text-muted">
        <CubeLoader />
        {t("auth.verify.checking")}
      </div>
    );
  return (
    <div className="space-y-6">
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
  if (sent) return <Done title="auth.forgot.sent" hint="auth.forgot.sentHint" href="/dang-nhap" label="auth.forgot.back" />;
  return (
    <div className="space-y-6">
      <form method="post" onSubmit={submit} className="space-y-5">
        <Input label={t("auth.forgot.email")} name="email" type="email" autoComplete="email" autoFocus required error={error} />
        <Button type="submit" loading={busy} disabled={!ready} className="w-full">
          {t("auth.forgot.submit")}
        </Button>
      </form>
      <p className="text-center text-sm">
        <TextLink href="/dang-nhap">{t("auth.forgot.back")}</TextLink>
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
  useStripToken();
  const [done, setDone] = useState(false);
  const { busy, ready, error, submit } = useSubmit(async (form) => {
    const { ok, data } = await postJson("reset-password", { token, password: form.get("password") });
    if (!ok) return data.code;
    setDone(true);
  });
  if (done) return <Done title="auth.reset.done" hint="auth.reset.doneHint" href="/dang-nhap" label="auth.login.submit" />;
  if (!token) return <Done title="auth.reset.missing" hint="auth.reset.missingHint" href="/quen-mat-khau" label="auth.reset.again" tone="warning" />;
  return (
    <form method="post" onSubmit={submit} className="space-y-5">
      <Input
        label={t("auth.reset.password")}
        name="password"
        type="password"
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
