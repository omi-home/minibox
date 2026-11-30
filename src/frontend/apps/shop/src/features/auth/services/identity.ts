import { createIdentityClient, type IdentityClient } from "@minibox/api-clients";
import { type NextRequest, NextResponse } from "next/server";
import { clearSession, type Session, writeSession } from "@/lib/session";

/**
 * Tạo client identity (sinh từ OpenAPI) trỏ tới mạng nội bộ `IDENTITY_URL`; request ghi tự kèm `Idempotency-Key`.
 *
 * @param bearer - Access token khi endpoint cần xác thực.
 * @returns Client identity có kiểu.
 * @throws Error khi thiếu `IDENTITY_URL`.
 */
export function identity(bearer?: string): IdentityClient {
  const base = process.env.IDENTITY_URL;
  if (!base) throw new Error("Thiếu IDENTITY_URL");
  // Response chứa token: không để Next cache fetch.
  return createIdentityClient(base, {
    fetch: (r) => fetch(r, { cache: "no-store" }),
    ...(bearer ? { headers: { authorization: `Bearer ${bearer}` } } : {}),
  });
}

/**
 * IP người dùng cuối do Caddy ghi vào `X-Forwarded-For` (lấy phần tử cuối để client không chèn IP giả lên đầu).
 *
 * @param request - Request tới BFF.
 * @returns IP, hoặc `127.0.0.1` khi chạy không qua proxy (dev).
 */
export function clientIp(request: NextRequest): string {
  return request.headers.get("x-forwarded-for")?.split(",").at(-1)?.trim() || "127.0.0.1";
}

/**
 * Chuyển kết quả endpoint token của identity thành response cho trình duyệt: thành công → 200 `{ mfaRequired }` + cookie phiên;
 * lỗi → cùng mã HTTP kèm `{ code }`. Token không bao giờ nằm trong thân response.
 *
 * @param result - Kết quả openapi-fetch: `data` là `TokenResponse`, `error` là ProblemDetails.
 * @returns Response cho trình duyệt.
 * @remarks Phiên `mfaRequired` (khách đã bật MFA, mới qua mật khẩu) vẫn được niêm phong vào cookie để gọi bước nhập mã, nhưng
 * {@link signedIn} không coi là đã đăng nhập (247.18).
 */
export function sessionResponse(result: { data?: Session; error?: unknown; response: Response }): NextResponse {
  if (result.data) {
    const session: Session = { ...result.data, mfaRequired: result.data.mfaRequired === true };
    return writeSession(NextResponse.json({ mfaRequired: session.mfaRequired }), session);
  }
  return errorResponse(result);
}

/**
 * Chuyển kết quả lệnh không trả dữ liệu (đăng ký, xác minh email, quên/đặt lại mật khẩu) thành 204 hoặc lỗi `{ code }`.
 *
 * @param result - Kết quả openapi-fetch.
 * @returns Response cho trình duyệt.
 */
export function emptyResponse(result: { error?: unknown; response: Response }): NextResponse {
  return result.response.ok ? new NextResponse(null, { status: 204 }) : errorResponse(result);
}

function errorResponse(result: { error?: unknown; response: Response }): NextResponse {
  const code = (result.error as { code?: unknown } | undefined)?.code;
  const response = NextResponse.json({ code: typeof code === "string" ? code : "unknown" }, { status: result.response.status });
  return result.response.status === 401 ? clearSession(response) : response;
}

/**
 * Cho biết phiên là đăng nhập đầy đủ (không còn chờ bước MFA).
 *
 * @param session - Phiên đọc từ cookie.
 * @returns `true` khi có phiên và không `mfaRequired`.
 */
export function signedIn(session: Session | undefined): boolean {
  return !!session && !session.mfaRequired;
}
