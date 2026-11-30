import { type NextRequest, NextResponse } from "next/server";
import { clientIp, emptyResponse, identity, sessionResponse } from "@/features/auth/services/identity";
import { clearLink, readLink } from "@/features/auth/services/oauth";
import { clearSession, readSession, type Session, sameOrigin } from "@/lib/session";

type Body = Partial<Record<"email" | "username" | "password" | "identifier" | "code" | "token", string>>;

const str = (v: unknown) => (typeof v === "string" ? v : "");
const opt = (v: unknown) => (typeof v === "string" && v.trim() ? v : null);
const noLink = () => NextResponse.json({ code: "oauth_state" }, { status: 400 });

/**
 * Sau khi đăng nhập đủ (mật khẩu, hoặc mật khẩu + MFA) mà đang chờ liên kết Google/Facebook (spec §3.3): khách vừa chứng minh là chủ
 * tài khoản có email trùng, nên liên kết bằng access token mới rồi xóa cookie liên kết. Phiên còn chờ MFA thì giữ cookie cho bước sau.
 */
const loginAndLink = async (request: NextRequest, result: { data?: Session; error?: unknown; response: Response }) => {
  const response = sessionResponse(result);
  const link = readLink(request);
  if (!link || !result.data || result.data.mfaRequired) return response;
  const linked = await identity(result.data.accessToken).POST("/auth/social/link", { body: { linkToken: link.token } }).catch(() => undefined);
  // Liên kết lỗi (hết hạn…) không làm hỏng lần đăng nhập vừa thành công; khách đăng nhập Google lại để thử lại.
  return clearLink(NextResponse.json({ mfaRequired: false, linked: linked?.response.ok === true }, { headers: response.headers }));
};

/** Mỗi thao tác xác thực của khách → một lời gọi identity (mạng nội bộ). */
const actions: Record<string, (b: Body, request: NextRequest) => Promise<NextResponse>> = {
  register: async (b, r) =>
    emptyResponse(await identity().POST("/auth/register", { body: { email: opt(b.email), username: opt(b.username), password: str(b.password), ip: clientIp(r) } })),
  "verify-email": async (b) =>
    emptyResponse(await identity().POST("/auth/email/verify", { body: { email: opt(b.email), code: opt(b.code), token: opt(b.token) } })),
  "resend-email": async (b, r) => emptyResponse(await identity().POST("/auth/email/resend", { body: { email: str(b.email), ip: clientIp(r) } })),
  login: async (b, r) => loginAndLink(r, await identity().POST("/auth/login", { body: { identifier: str(b.identifier), password: str(b.password), ip: clientIp(r) } })),
  mfa: async (b, r) => {
    const session = readSession(r);
    if (!session) return NextResponse.json({ code: "unauthenticated" }, { status: 401 });
    return loginAndLink(r, await identity(session.accessToken).POST("/auth/mfa/verify", { body: { code: str(b.code), refreshToken: session.refreshToken } }));
  },
  "link-code": async (_, r) => {
    const link = readLink(r);
    return link ? emptyResponse(await identity().POST("/auth/social/link/code", { body: { linkToken: link.token } })) : noLink();
  },
  "link-verify": async (b, r) => {
    const link = readLink(r);
    if (!link) return noLink();
    const result = await identity().POST("/auth/social/link/verify", { body: { linkToken: link.token, code: str(b.code) } });
    const response = sessionResponse(result);
    return result.data ? clearLink(response) : response;
  },
  "forgot-password": async (b, r) => emptyResponse(await identity().POST("/auth/password/forgot", { body: { email: str(b.email), ip: clientIp(r) } })),
  "reset-password": async (b) => emptyResponse(await identity().POST("/auth/password/reset", { body: { token: str(b.token), password: str(b.password) } })),
  logout: async (_, r) => {
    const session = readSession(r);
    // Identity lỗi vẫn xóa cookie: khách đã yêu cầu thoát; refresh token tự hết hạn.
    if (session) await identity().POST("/auth/logout", { body: { refreshToken: session.refreshToken } }).catch(() => undefined);
    return clearSession(new NextResponse(null, { status: 204 }));
  },
};

/**
 * BFF xác thực của khách (`/api/auth/<thao tác>`): đăng ký, xác minh/gửi lại email, đăng nhập, MFA, liên kết Google/Facebook khi
 * email trùng (gửi mã, nhập mã, hoặc tự liên kết sau khi đăng nhập tài khoản cũ), quên/đặt lại mật khẩu, đăng xuất. Token chỉ nằm trong cookie phiên mã hóa; IP lấy từ header do Caddy ghi, không tin body.
 *
 * @param request - Thân JSON theo thao tác.
 * @param context - `params.action` là tên thao tác.
 * @returns Kết quả của thao tác; 403 khi sai `Origin`; 404 khi thao tác lạ; lỗi của identity dạng `{ code }`.
 */
export async function POST(request: NextRequest, context: { params: Promise<{ action: string }> }) {
  if (!sameOrigin(request)) return NextResponse.json({ code: "bad_origin" }, { status: 403 });
  const { action } = await context.params;
  const run = Object.hasOwn(actions, action) ? actions[action] : undefined;
  if (!run) return NextResponse.json({ code: "not_found" }, { status: 404 });
  const body = (await request.json().catch(() => ({}))) as Body;
  return run(body && typeof body === "object" ? body : {}, request);
}
