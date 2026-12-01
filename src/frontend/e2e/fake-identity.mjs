// Identity giả cho e2e admin và shop: cùng hợp đồng HTTP với contracts/openapi/identity.json (/auth/*), dữ liệu trong bộ nhớ.
// Email "gửi" đi nằm trong hộp thư giả: GET /_mail?to=<email> trả thư mới nhất { subject, text } (thay Mailpit khi e2e).
// ponytail: thay bằng identity thật khi e2e chạy trên stack Compose (#219); hành vi thật đã có AuthApiTests ac208_1 phía .NET.
import { randomBytes, randomUUID } from "node:crypto";
import { createServer } from "node:http";
import { base32, totp } from "./totp.mjs";

const PASSWORD = "Mat-khau-du-dai-1";
const SHOP = "http://localhost:3100";
const account = (kind, extra = {}) => ({ id: randomUUID(), kind, password: PASSWORD, verified: true, secret: undefined, confirmed: false, lastStep: -1, recovery: [], ...extra });
// Nhân viên: `moi` chưa bật MFA; `cu` đã bật với secret cố định (e2e tự tính mã TOTP). Khách `khach-mfa` đã bật MFA.
const accounts = {
  "moi@minibox.vn": account("staff"),
  "cu@minibox.vn": account("staff", { secret: "JBSWY3DPEHPK3PXP", confirmed: true }),
  "khach-mfa@minibox.vn": account("customer", { secret: "JBSWY3DPEHPK3PXP", confirmed: true }),
};
const links = new Map(); // "<provider>:<subject>" → email tài khoản đã liên kết
const linkRequests = new Map(); // link token → { email, provider, subject, code }
const linkTo = (r) => {
  links.set(`${r.provider}:${r.subject}`, r.email);
  for (const [t, x] of linkRequests) if (x === r) linkRequests.delete(t);
};
const mails = new Map(); // email → thư mới nhất
const verifyTokens = new Map(); // token link xác minh → email
const resetTokens = new Map(); // token link đặt lại → email
const weak = (p) => (String(p ?? "").length < 10 ? [400, { code: "Identity.PasswordTooShort" }] : undefined);
const sendVerification = (email) => {
  const a = accounts[email];
  a.code = String(Math.floor(Math.random() * 1e6)).padStart(6, "0");
  const token = randomBytes(16).toString("hex");
  verifyTokens.set(token, email);
  mails.set(email, { subject: "Mã xác minh Minibox", text: `Mã: ${a.code}
Link: ${SHOP}/verify-email?token=${token}` });
};
const access = new Map(); // access token → tài khoản
const refresh = new Map(); // refresh token → { a, amr }

const matchStep = (a, code) => {
  const now = Math.floor(Date.now() / 30_000);
  return [now - 1, now, now + 1].find((s) => s > a.lastStep && totp(a.secret, s) === code);
};

const tokens = (a, amr) => {
  const at = randomBytes(16).toString("hex");
  const rt = randomBytes(16).toString("hex");
  access.set(at, a);
  refresh.set(rt, { a, amr });
  return {
    accessToken: at,
    accessTokenExpiresAt: new Date(Date.now() + 300_000).toISOString(),
    refreshToken: rt,
    refreshTokenExpiresAt: new Date(Date.now() + 3_600_000).toISOString(),
    authMethods: amr,
    mfaRequired: (a.kind === "staff" || a.confirmed) && !amr.includes("mfa"),
  };
};

const routes = {
  "/auth/register": (b) => {
    const email = String(b.email ?? "").trim().toLowerCase();
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email)) return [400, { code: "Identity.InvalidEmail" }];
    if (weak(b.password)) return weak(b.password);
    if (accounts[email]) return [204]; // không tiết lộ email đã có tài khoản
    accounts[email] = account("customer", { password: b.password, verified: false });
    sendVerification(email);
    return [204];
  },
  "/auth/email/verify": (b) => {
    const email = b.token ? verifyTokens.get(b.token) : String(b.email ?? "").toLowerCase();
    const a = accounts[email];
    if (!a || a.verified || (b.token ? false : a.code !== b.code)) return a?.verified ? [204] : [400, { code: "Identity.InvalidEmailVerification" }];
    a.verified = true;
    return [204];
  },
  "/auth/email/resend": (b) => {
    const email = String(b.email ?? "").toLowerCase();
    if (accounts[email] && !accounts[email].verified) sendVerification(email);
    return [204];
  },
  "/auth/password/forgot": (b) => {
    const email = String(b.email ?? "").toLowerCase();
    if (accounts[email]) {
      const token = randomBytes(16).toString("hex");
      resetTokens.set(token, email);
      mails.set(email, { subject: "Đặt lại mật khẩu Minibox", text: `Link: ${SHOP}/reset-password?token=${token}` });
    }
    return [204];
  },
  "/auth/password/reset": (b) => {
    const email = resetTokens.get(b.token);
    if (!email) return [400, { code: "Identity.InvalidPasswordReset" }];
    if (weak(b.password)) return weak(b.password);
    resetTokens.delete(b.token);
    Object.assign(accounts[email], { password: b.password, verified: true });
    for (const [rt, s] of refresh) if (s.a === accounts[email]) refresh.delete(rt);
    return [204];
  },
  "/auth/login": (b) => {
    const a = accounts[String(b.identifier).toLowerCase()];
    return a && b.password === a.password ? [200, tokens(a, ["pwd"])] : [400, { code: "Identity.InvalidCredentials" }];
  },
  // Code giả do shop dựng (lib/oauth.ts fakeCode): "fake." + base64url JSON { Subject, Email }.
  "/auth/social/login": (b) => {
    const { Subject: subject, Email: email } = JSON.parse(Buffer.from(String(b.code).slice(5), "base64url").toString());
    const linked = links.get(`${b.provider}:${subject}`);
    if (linked) return [200, tokens(accounts[linked], [b.provider])];
    if (accounts[email]) {
      const token = randomBytes(32).toString("base64url");
      linkRequests.set(token, { email, provider: b.provider, subject });
      return [409, { code: "Identity.SocialEmailTaken", details: [token] }];
    }
    accounts[email] = account("customer", { password: undefined });
    links.set(`${b.provider}:${subject}`, email);
    return [200, tokens(accounts[email], [b.provider])];
  },
  "/auth/social/link/code": (b) => {
    const r = linkRequests.get(b.linkToken);
    if (!r) return [400, { code: "Identity.InvalidSocialLink" }];
    r.code = String(Math.floor(Math.random() * 1e6)).padStart(6, "0");
    mails.set(r.email, { subject: `Mã liên kết Minibox: ${r.code}`, text: `Mã xác minh: ${r.code}` });
    return [204];
  },
  "/auth/social/link/verify": (b) => {
    const r = linkRequests.get(b.linkToken);
    if (!r || !r.code || r.code !== b.code) return [400, { code: "Identity.InvalidSocialLink" }];
    linkTo(r);
    return [200, tokens(accounts[r.email], [r.provider])];
  },
  "/auth/social/link": (b, a) => {
    const r = linkRequests.get(b.linkToken);
    if (!r || accounts[r.email] !== a) return [400, { code: "Identity.InvalidSocialLink" }];
    linkTo(r);
    return [204];
  },
  "/auth/mfa/enrollment": (_, a) => {
    if (a.confirmed) return [400, { code: "Identity.MfaAlreadyEnrolled" }];
    a.secret = base32(randomBytes(20));
    return [200, { secret: a.secret, otpauthUri: `otpauth://totp/Minibox:x?secret=${a.secret}&issuer=Minibox` }];
  },
  "/auth/mfa/enrollment/confirm": (b, a) => {
    if (!a.secret || a.confirmed) return [400, { code: "Identity.MfaNotEnrolled" }];
    const step = matchStep(a, b.code);
    if (step === undefined) return [400, { code: "Identity.InvalidMfaCode" }];
    Object.assign(a, { confirmed: true, lastStep: step, recovery: Array.from({ length: 10 }, () => randomBytes(5).toString("hex")) });
    return [200, [...a.recovery]];
  },
  "/auth/mfa/verify": (b, a) => {
    if (!a.confirmed) return [400, { code: "Identity.MfaNotEnrolled" }];
    const step = matchStep(a, b.code);
    const r = a.recovery.indexOf(b.code);
    if (step === undefined && r < 0) return [400, { code: "Identity.InvalidMfaCode" }];
    if (step !== undefined) a.lastStep = step;
    else a.recovery.splice(r, 1);
    refresh.delete(b.refreshToken);
    return [200, tokens(a, ["pwd", "mfa"])];
  },
  "/auth/refresh": (b) => {
    const s = refresh.get(b.refreshToken);
    if (!s) return [401, { code: "Identity.InvalidRefreshToken" }];
    refresh.delete(b.refreshToken);
    return [200, tokens(s.a, s.amr)];
  },
  "/auth/logout": (b) => {
    refresh.delete(b.refreshToken);
    return [204];
  },
};
const needsBearer = new Set(["/auth/mfa/enrollment", "/auth/mfa/enrollment/confirm", "/auth/mfa/verify", "/auth/social/link"]);

createServer(async (req, res) => {
  if (req.method === "GET" && req.url.startsWith("/_mail?")) {
    const mail = mails.get(new URL(req.url, "http://x").searchParams.get("to")?.toLowerCase());
    return res.writeHead(mail ? 200 : 404, { "content-type": "application/json" }).end(JSON.stringify(mail ?? { code: "not_found" }));
  }
  let raw = "";
  for await (const chunk of req) raw += chunk;
  const route = req.method === "POST" && routes[req.url];
  const a = access.get(req.headers.authorization?.replace(/^Bearer /, ""));
  // Như identity Go (#605): /auth/* không dùng Idempotency-Key; lỗi là application/problem+json.
  const [status, body] = !route
    ? [404, { code: "not_found" }]
    : needsBearer.has(req.url) && !a
      ? [401, { code: "unauthenticated" }]
      : route(raw ? JSON.parse(raw) : {}, a);
  const type = status >= 400 ? "application/problem+json" : "application/json";
  res.writeHead(status, body ? { "content-type": type } : {}).end(body ? JSON.stringify(status >= 400 ? { type: `urn:minibox:error:${body.code}`, title: body.code, status, ...body } : body) : undefined);
}).listen(Number(process.env.PORT ?? 5199));
