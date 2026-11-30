using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Application.Features.Sessions.Commands.SocialLogin;

/// <summary>Lệnh đăng nhập Google/Facebook (spec §3.3): BFF đã chạy OAuth2 authorization code + PKCE, chuyển code và verifier cho identity xác minh.</summary>
/// <param name="Provider">Mã provider (<c>google</c>, <c>facebook</c>).</param>
/// <param name="Code">Authorization code provider trả về.</param>
/// <param name="CodeVerifier">PKCE code verifier (RFC 7636: 43–128 ký tự).</param>
/// <param name="RedirectUri">Redirect URI tuyệt đối đã dùng khi xin code.</param>
public sealed record SocialLogin(string? Provider, string? Code, string? CodeVerifier, string? RedirectUri) : ICommand<TokenResponse>;

/// <summary>Kiểm dạng code, verifier và redirect URI trước khi gọi provider.</summary>
public sealed class SocialLoginValidator : AbstractValidator<SocialLogin>
{
    /// <summary>Khai báo luật: code 1–2048 ký tự; verifier đúng RFC 7636; redirect URI tuyệt đối http(s) tối đa 2048 ký tự.</summary>
    public SocialLoginValidator()
    {
        RuleFor(x => x.Code).NotEmpty().MaximumLength(2048);
        RuleFor(x => x.CodeVerifier).NotEmpty().Matches("^[A-Za-z0-9._~-]{43,128}$");
        RuleFor(x => x.RedirectUri).NotEmpty().MaximumLength(2048)
            .Must(u => Uri.TryCreate(u, UriKind.Absolute, out var uri) && uri.Scheme is "https" or "http").WithMessage("Redirect URI không hợp lệ.");
    }
}

/// <summary>Đổi code lấy danh tính rồi mở phiên: danh tính đã liên kết → đăng nhập tài khoản đó; email mới → tạo tài khoản khách;
/// email đã có tài khoản → từ chối, không tự gộp: ghi yêu cầu liên kết chờ xác minh (mã email hoặc đăng nhập tài khoản cũ).</summary>
/// <param name="providers">Các provider đang bật.</param>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="sessions">Mở phiên.</param>
/// <param name="time">Đồng hồ.</param>
/// <remarks>Phiên mở với <c>amr = [&lt;provider&gt;]</c>. Không đếm sai theo IP: code do provider cấp một lần, đoán mò vô ích.
/// Hai lệnh song song cùng email mới vỡ unique <c>account.email</c> ở commit (500), không tạo trùng.</remarks>
public sealed class SocialLoginHandler(IEnumerable<IExternalIdentityProvider> providers, IAccountRepository accounts, SessionIssuer sessions,
    TimeProvider time) : ICommandHandler<SocialLogin, TokenResponse>
{
    /// <inheritdoc/>
    /// <returns>Cặp token; lỗi <see cref="IdentityErrors.SocialProviderUnavailable"/>, <see cref="IdentityErrors.SocialLoginFailed"/>,
    /// <see cref="IdentityErrors.SocialEmailUnverified"/> hoặc <see cref="IdentityErrors.SocialEmailTaken"/> (link token ở <c>details[0]</c>, dùng cho
    /// <c>RequestSocialLinkCode</c>/<c>VerifySocialLink</c>/<c>LinkSocialLogin</c>).</returns>
    public async ValueTask<Result<TokenResponse>> Handle(SocialLogin command, CancellationToken cancellationToken)
    {
        var provider = providers.FirstOrDefault(p => p.Name == command.Provider);
        if (provider is null)
            return IdentityErrors.SocialProviderUnavailable;
        var identity = await provider.ExchangeAsync(command.Code!, command.CodeVerifier!, command.RedirectUri!, cancellationToken);
        if (identity is null || string.IsNullOrEmpty(identity.Subject))
            return IdentityErrors.SocialLoginFailed;

        if (await accounts.FindByExternalLoginAsync(provider.Name, identity.Subject, cancellationToken) is { } linked)
            return await sessions.OpenAsync(linked, [provider.Name], cancellationToken);

        if (identity is not { Email: { Length: > 0 } email, EmailVerified: true })
            return IdentityErrors.SocialEmailUnverified;
        if (await accounts.FindByLoginAsync(Account.NormalizeLogin(email), cancellationToken) is { } existing)
        {
            // Không tự gộp (spec §3.3): ghi yêu cầu liên kết chờ xác minh, trả link token để BFF giữ.
            var account = await accounts.GetForUpdateAsync(existing.Id, cancellationToken);
            var token = account!.RequestExternalLink(provider.Name, identity.Subject, time.GetUtcNow());
            if (await accounts.UpdateAsync(account, account.Version, cancellationToken) is { IsFailure: true } conflict)
                return conflict.Error;
            return (IdentityErrors.SocialEmailTaken with { Details = [token] }).WithCommit();
        }
        var registered = Account.RegisterExternal(provider.Name, identity.Subject, email, time.GetUtcNow());
        if (registered.IsFailure)
            return registered.Error;
        await accounts.AddAsync(registered.Value, cancellationToken);
        return await sessions.OpenAsync(registered.Value, [provider.Name], cancellationToken);
    }
}
