using Mediator;
using Minibox.BuildingBlocks.Web;
using Minibox.Identity.Application.Features.Accounts.Commands.RegisterCustomer;
using Minibox.Identity.Application.Features.Accounts.Commands.RequestPasswordReset;
using Minibox.Identity.Application.Features.Accounts.Commands.ResendEmailVerification;
using Minibox.Identity.Application.Features.Accounts.Commands.ResetPassword;
using Minibox.Identity.Application.Features.Accounts.Commands.VerifyEmail;
using Minibox.Identity.Application.Features.Mfa.Commands.BeginMfaEnrollment;
using Minibox.Identity.Application.Features.Mfa.Commands.ConfirmMfaEnrollment;
using Minibox.Identity.Application.Features.Mfa.Commands.DisableMfa;
using Minibox.Identity.Application.Features.Mfa.Commands.VerifyMfa;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Application.Features.Sessions.Commands.Login;
using Minibox.Identity.Application.Features.Sessions.Commands.Logout;
using Minibox.Identity.Application.Features.Sessions.Commands.RefreshSession;
using Minibox.Identity.Application.Features.Sessions.Commands.SocialLink;
using Minibox.Identity.Application.Features.Sessions.Commands.SocialLogin;

namespace Minibox.Identity.Api.Endpoints.Auth;

/// <summary>Thân request đăng nhập mật khẩu do BFF gửi.</summary>
/// <param name="Identifier">Email hoặc username.</param>
/// <param name="Password">Mật khẩu.</param>
/// <param name="Ip">IP người dùng cuối mà BFF thấy (dùng để giới hạn đăng nhập sai).</param>
public sealed record LoginRequest(string Identifier, string Password, string Ip);

/// <summary>Thân request đăng nhập Google/Facebook do BFF gửi sau khi provider chuyển hướng về.</summary>
/// <param name="Provider">Mã provider (<c>google</c>, <c>facebook</c>).</param>
/// <param name="Code">Authorization code provider trả về.</param>
/// <param name="CodeVerifier">PKCE code verifier BFF giữ từ lúc bắt đầu.</param>
/// <param name="RedirectUri">Redirect URI đã dùng khi xin code.</param>
public sealed record SocialLoginRequest(string Provider, string Code, string CodeVerifier, string RedirectUri);

/// <summary>Thân request thao tác trên yêu cầu liên kết danh tính (gửi mã, liên kết sau khi đăng nhập tài khoản cũ).</summary>
/// <param name="LinkToken">Link token trong <c>details[0]</c> của lỗi <c>Identity.SocialEmailTaken</c>.</param>
public sealed record SocialLinkRequest(string LinkToken);

/// <summary>Thân request liên kết bằng mã gửi tới email của tài khoản có sẵn.</summary>
/// <param name="LinkToken">Link token của yêu cầu.</param>
/// <param name="Code">Mã 6 chữ số trong email.</param>
public sealed record SocialLinkVerifyRequest(string LinkToken, string Code);

/// <summary>Thân request đăng ký tài khoản khách.</summary>
/// <param name="Email">Email; cần ít nhất một trong email/username.</param>
/// <param name="Username">Username.</param>
/// <param name="Password">Mật khẩu.</param>
/// <param name="Ip">IP người dùng do BFF chuyển tiếp.</param>
public sealed record RegisterRequest(string? Email, string? Username, string Password, string Ip);

/// <summary>Thân request xác minh email: <c>token</c> của link, hoặc <c>email</c> + <c>code</c>.</summary>
/// <param name="Email">Email đã đăng ký (khi nhập mã).</param>
/// <param name="Code">Mã 6 chữ số.</param>
/// <param name="Token">Token trong link.</param>
public sealed record VerifyEmailRequest(string? Email, string? Code, string? Token);

/// <summary>Thân request gửi lại mã xác minh email.</summary>
/// <param name="Email">Email đã đăng ký.</param>
/// <param name="Ip">IP người dùng do BFF chuyển tiếp.</param>
public sealed record ResendEmailVerificationRequest(string Email, string Ip);

/// <summary>Thân request quên mật khẩu.</summary>
/// <param name="Email">Email đã đăng ký.</param>
/// <param name="Ip">IP người dùng do BFF chuyển tiếp.</param>
public sealed record ForgotPasswordRequest(string Email, string Ip);

/// <summary>Thân request đặt mật khẩu mới.</summary>
/// <param name="Token">Token trong link đặt lại.</param>
/// <param name="Password">Mật khẩu mới.</param>
public sealed record ResetPasswordRequest(string Token, string Password);

/// <summary>Thân request xác minh MFA (sau mật khẩu hoặc khi xác thực lại).</summary>
/// <param name="Code">Mã TOTP 6 chữ số hoặc mã khôi phục.</param>
/// <param name="RefreshToken">Refresh token của phiên hiện tại (không bắt buộc), bị thu hồi khi xác minh thành công.</param>
public sealed record MfaVerifyRequest(string Code, string? RefreshToken = null);

/// <summary>Thân request xác nhận đăng ký MFA.</summary>
/// <param name="Code">Mã 6 chữ số từ secret vừa quét.</param>
public sealed record MfaConfirmRequest(string Code);

/// <summary>Thân request làm mới hoặc đăng xuất.</summary>
/// <param name="RefreshToken">Refresh token hiện tại.</param>
public sealed record RefreshRequest(string RefreshToken);

/// <summary>API phiên cho BFF (spec §3.2, §3.5): token chỉ trả cho BFF trong mạng nội bộ, BFF giữ trong cookie mã hoá.
/// POST vẫn cần <c>Idempotency-Key</c> như mọi API ghi.</summary>
public static class AuthEndpoints
{
    /// <summary>Map <c>/auth/register</c>, <c>/auth/email/*</c>, <c>/auth/password/*</c>, <c>/auth/login</c>, <c>/auth/social/*</c>, <c>/auth/mfa/*</c>, <c>/auth/refresh</c>, <c>/auth/logout</c>.</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapAuthEndpoints(this IEndpointRouteBuilder endpoints)
    {
        var auth = endpoints.MapGroup("/auth").WithTags("Auth");
        // Đăng ký khách: 204 cả khi email/username đã có (không tiết lộ tài khoản tồn tại).
        auth.MapPost("register", async (RegisterRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new RegisterCustomer(body.Email, body.Username, body.Password, body.Ip), ct)).ToHttpResult()).Produces(StatusCodes.Status204NoContent);
        // Xác minh email (spec §3.4): 204; gửi lại trả 204 cả khi email không có tài khoản hoặc đã xác minh.
        auth.MapPost("email/verify", async (VerifyEmailRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new VerifyEmail(body.Email, body.Code, body.Token), ct)).ToHttpResult()).Produces(StatusCodes.Status204NoContent);
        auth.MapPost("email/resend", async (ResendEmailVerificationRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new ResendEmailVerification(body.Email, body.Ip), ct)).ToHttpResult()).Produces(StatusCodes.Status204NoContent);
        // Quên mật khẩu: 204 cả khi email không có tài khoản; đặt lại thu hồi mọi phiên của tài khoản.
        auth.MapPost("password/forgot", async (ForgotPasswordRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new RequestPasswordReset(body.Email, body.Ip), ct)).ToHttpResult()).Produces(StatusCodes.Status204NoContent);
        auth.MapPost("password/reset", async (ResetPasswordRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new ResetPassword(body.Token, body.Password), ct)).ToHttpResult()).Produces(StatusCodes.Status204NoContent);
        auth.MapPost("login", async (LoginRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new Login(body.Identifier, body.Password, body.Ip), ct)).ToHttpResult()).Produces<TokenResponse>();
        // Google/Facebook (spec §3.3): email mới tạo tài khoản; email đã có tài khoản trả 409 kèm link token (details[0]), không tự gộp.
        auth.MapPost("social/login", async (SocialLoginRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new SocialLogin(body.Provider, body.Code, body.CodeVerifier, body.RedirectUri), ct)).ToHttpResult()).Produces<TokenResponse>();
        // Xác minh để liên kết: mã gửi tới email của tài khoản có sẵn, hoặc phiên vừa đăng nhập của chính tài khoản đó.
        auth.MapPost("social/link/code", async (SocialLinkRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new RequestSocialLinkCode(body.LinkToken), ct)).ToHttpResult()).Produces(StatusCodes.Status204NoContent);
        auth.MapPost("social/link/verify", async (SocialLinkVerifyRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new VerifySocialLink(body.LinkToken, body.Code), ct)).ToHttpResult()).Produces<TokenResponse>();
        auth.MapPost("social/link", async (SocialLinkRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new LinkSocialLogin(body.LinkToken), ct)).ToHttpResult()).RequireAuthorization().Produces(StatusCodes.Status204NoContent);
        // Gỡ liên kết: phiên phải xác thực trong 5 phút (kèm mfa nếu đã bật), không thì 401 step_up_required; phải còn một cách đăng nhập.
        auth.MapDelete("social/{provider}", async (string provider, ISender sender, CancellationToken ct) =>
            (await sender.Send(new UnlinkSocialLogin(provider), ct)).ToHttpResult()).RequireAuthorization().Produces(StatusCodes.Status204NoContent);
        // Yếu tố thứ hai và xác thực lại: tài khoản lấy từ access token (sub), không từ body; phiên cũ (chỉ pwd) bị thu hồi.
        auth.MapPost("mfa/verify", [AllowWithoutMfa] async (MfaVerifyRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new VerifyMfa(body.Code, body.RefreshToken), ct)).ToHttpResult()).RequireAuthorization().Produces<TokenResponse>();
        auth.MapPost("mfa/enrollment", [AllowWithoutMfa] async (ISender sender, CancellationToken ct) =>
            (await sender.Send(new BeginMfaEnrollment(), ct)).ToHttpResult()).RequireAuthorization().Produces<MfaEnrollment>();
        auth.MapPost("mfa/enrollment/confirm", [AllowWithoutMfa] async (MfaConfirmRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new ConfirmMfaEnrollment(body.Code), ct)).ToHttpResult()).RequireAuthorization().Produces<IReadOnlyList<string>>();
        // Khách tự tắt MFA: thao tác nhạy cảm, phiên phải có mfa trong 5 phút (không thì 401 step_up_required); nhân viên bị từ chối.
        auth.MapPost("mfa/disable", [Sensitive] async (ISender sender, CancellationToken ct) =>
            (await sender.Send(new DisableMfa(), ct)).ToHttpResult()).RequireAuthorization().Produces(StatusCodes.Status204NoContent);
        auth.MapPost("refresh",async (RefreshRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new RefreshSession(body.RefreshToken), ct)).ToHttpResult()).Produces<TokenResponse>();
        auth.MapPost("logout", async (RefreshRequest body, ISender sender, CancellationToken ct) =>
            (await sender.Send(new Logout(body.RefreshToken), ct)).ToHttpResult()).Produces(StatusCodes.Status204NoContent);
        return endpoints;
    }
}
