using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Application.Features.Sessions.Commands.SocialLink;

/// <summary>Lệnh gửi mã 6 chữ số tới email của tài khoản có sẵn để xác minh yêu cầu liên kết (spec §3.3).</summary>
/// <param name="LinkToken">Link token identity trả trong <c>details[0]</c> của lỗi <c>Identity.SocialEmailTaken</c>.</param>
public sealed record RequestSocialLinkCode(string? LinkToken) : ICommand;

/// <summary>Lệnh liên kết bằng mã email rồi mở phiên của tài khoản có sẵn.</summary>
/// <param name="LinkToken">Link token của yêu cầu.</param>
/// <param name="Code">Mã 6 chữ số trong email.</param>
public sealed record VerifySocialLink(string? LinkToken, string? Code) : ICommand<TokenResponse>;

/// <summary>Lệnh liên kết cho chủ tài khoản vừa đăng nhập lại tài khoản có sẵn (tài khoản lấy từ access token).</summary>
/// <param name="LinkToken">Link token của yêu cầu.</param>
public sealed record LinkSocialLogin(string? LinkToken) : ICommand;

/// <summary>Lệnh gỡ danh tính Google/Facebook khỏi tài khoản của người gọi; cần phiên vừa xác thực.</summary>
/// <param name="Provider">Mã provider.</param>
public sealed record UnlinkSocialLogin(string? Provider) : ICommand;

/// <summary>Kiểm dạng link token (base64url 256 bit) trước khi băm/tra DB.</summary>
public sealed class RequestSocialLinkCodeValidator : AbstractValidator<RequestSocialLinkCode>
{
    /// <summary>Khai báo luật.</summary>
    public RequestSocialLinkCodeValidator() => RuleFor(x => x.LinkToken).NotEmpty().MaximumLength(64);
}

/// <summary>Kiểm dạng link token và mã.</summary>
public sealed class VerifySocialLinkValidator : AbstractValidator<VerifySocialLink>
{
    /// <summary>Khai báo luật.</summary>
    public VerifySocialLinkValidator()
    {
        RuleFor(x => x.LinkToken).NotEmpty().MaximumLength(64);
        RuleFor(x => x.Code).NotEmpty().MaximumLength(16);
    }
}

/// <summary>Kiểm dạng link token.</summary>
public sealed class LinkSocialLoginValidator : AbstractValidator<LinkSocialLogin>
{
    /// <summary>Khai báo luật.</summary>
    public LinkSocialLoginValidator() => RuleFor(x => x.LinkToken).NotEmpty().MaximumLength(64);
}

/// <summary>Kiểm provider.</summary>
public sealed class UnlinkSocialLoginValidator : AbstractValidator<UnlinkSocialLogin>
{
    /// <summary>Khai báo luật.</summary>
    public UnlinkSocialLoginValidator() => RuleFor(x => x.Provider).NotEmpty().MaximumLength(32);
}

/// <summary>Xác thực lại cho thao tác đổi cách đăng nhập: phiên của người gọi phải xác thực trong <see cref="MaxAge"/> và có <c>mfa</c>
/// nếu tài khoản đã bật MFA.</summary>
public static class Reauthentication
{
    /// <summary>Tuổi tối đa của <c>auth_time</c> (như step-up của endpoint nhạy cảm).</summary>
    public static readonly TimeSpan MaxAge = TimeSpan.FromMinutes(5);

    /// <summary>Kiểm phiên người gọi vừa xác thực.</summary>
    /// <param name="user">Người gọi.</param>
    /// <param name="account">Tài khoản của người gọi.</param>
    /// <param name="now">Thời điểm kiểm.</param>
    /// <returns>Thành công; lỗi <see cref="IdentityErrors.ReauthenticationRequired"/>.</returns>
    /// <remarks>Khác <c>[Sensitive]</c>: khách chưa bật MFA xác thực lại bằng mật khẩu hoặc Google/Facebook cũng đạt.</remarks>
    public static Result Check(ICurrentUser user, Account account, DateTimeOffset now) =>
        user.AuthTime is { } authTime && authTime <= now.AddMinutes(1) && now - authTime <= MaxAge
            && (!account.HasMfa || user.AuthMethods.Contains("mfa"))
            ? Result.Success()
            : IdentityErrors.ReauthenticationRequired;
}

/// <summary>Cấp mã liên kết mới và gửi tới email của tài khoản có sẵn (không phải email người dùng nhập).</summary>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="sender">Cổng email.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class RequestSocialLinkCodeHandler(IAccountRepository accounts, IEmailSender sender, TimeProvider time)
    : ICommandHandler<RequestSocialLinkCode>
{
    /// <inheritdoc/>
    /// <returns>Thành công khi đã gửi; lỗi <see cref="IdentityErrors.InvalidSocialLink"/> hoặc <see cref="IdentityErrors.SocialLinkCodeThrottled"/>.</returns>
    /// <remarks>Ghi mã trước rồi mới gửi; lỗi gửi làm lệnh rollback.</remarks>
    public async ValueTask<Result> Handle(RequestSocialLinkCode command, CancellationToken cancellationToken)
    {
        var token = command.LinkToken!.Trim();
        if (await accounts.FindIdByExternalLinkTokenAsync(ExternalLinkRequest.HashToken(token), cancellationToken) is not { } id
            || await accounts.GetForUpdateAsync(id, cancellationToken) is not { } account)
            return IdentityErrors.InvalidSocialLink;
        var issued = account.IssueExternalLinkCode(token, time.GetUtcNow());
        if (issued.IsFailure)
            return issued.Error;
        if (await accounts.UpdateAsync(account, account.Version, cancellationToken) is { IsFailure: true } conflict)
            return conflict;
        await sender.SendAsync(new EmailMessage(account.Email!, $"Mã liên kết Minibox: {issued.Value}",
            $"""
            Có người muốn liên kết tài khoản {account.ExternalLinkRequest!.Provider switch { "google" => "Google", _ => "Facebook" }} với tài khoản Minibox của bạn.

            Mã xác minh: {issued.Value}

            Mã hết hạn sau {(int)ExternalLinkRequest.Lifetime.TotalMinutes} phút. Nếu không phải bạn, hãy bỏ qua email này: tài khoản của bạn không thay đổi.
            """), cancellationToken);
        return Result.Success();
    }
}

/// <summary>Liên kết bằng mã email rồi mở phiên của tài khoản có sẵn với <c>amr = [&lt;provider&gt;]</c>.</summary>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="tokens">Refresh token (thu hồi phiên của tài khoản chưa xác minh bị đặt lại).</param>
/// <param name="sessions">Mở phiên.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class VerifySocialLinkHandler(IAccountRepository accounts, IRefreshTokenRepository tokens, SessionIssuer sessions, TimeProvider time)
    : ICommandHandler<VerifySocialLink, TokenResponse>
{
    /// <inheritdoc/>
    /// <returns>Cặp token (<see cref="TokenResponse.MfaRequired"/> khi tài khoản đã bật MFA); lỗi <see cref="IdentityErrors.InvalidSocialLink"/>.</returns>
    /// <remarks>Khoá dòng tài khoản để đếm sai tuần tự; sai vẫn commit bộ đếm.</remarks>
    public async ValueTask<Result<TokenResponse>> Handle(VerifySocialLink command, CancellationToken cancellationToken)
    {
        var token = command.LinkToken!.Trim();
        if (await accounts.FindIdByExternalLinkTokenAsync(ExternalLinkRequest.HashToken(token), cancellationToken) is not { } id
            || await accounts.GetForUpdateAsync(id, cancellationToken) is not { } account)
            return IdentityErrors.InvalidSocialLink;
        var now = time.GetUtcNow();
        var unverified = account.EmailVerifiedAt is null;
        var linked = account.ConfirmExternalLinkByCode(token, command.Code!.Trim(), now);
        if (await accounts.UpdateAsync(account, account.Version, cancellationToken) is { IsFailure: true } conflict)
            return conflict.Error;
        if (linked.IsFailure)
            return linked.Error.WithCommit();
        // Tài khoản chưa xác minh vừa bị đặt lại (mất mật khẩu đặt trước): phiên của người đăng ký trước không được sống tiếp.
        if (unverified)
            await tokens.RevokeAccountAsync(account.Id, now, cancellationToken);
        return await sessions.OpenAsync(account, [linked.Value], cancellationToken);
    }
}

/// <summary>Liên kết danh tính đang chờ vào tài khoản của người gọi khi yêu cầu thuộc đúng tài khoản đó.</summary>
/// <param name="user">Người gọi.</param>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class LinkSocialLoginHandler(ICurrentUser user, IAccountRepository accounts, TimeProvider time) : ICommandHandler<LinkSocialLogin>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="IdentityErrors.Unauthenticated"/>, <see cref="IdentityErrors.ReauthenticationRequired"/> hoặc
    /// <see cref="IdentityErrors.InvalidSocialLink"/> (token sai, hết hạn, của tài khoản khác).</returns>
    public async ValueTask<Result> Handle(LinkSocialLogin command, CancellationToken cancellationToken)
    {
        if (!Guid.TryParse(user.UserId, out var accountId) || await accounts.GetForUpdateAsync(accountId, cancellationToken) is not { } account)
            return IdentityErrors.Unauthenticated;
        var now = time.GetUtcNow();
        var fresh = Reauthentication.Check(user, account, now);
        if (fresh.IsFailure)
            return fresh;
        var linked = account.ConfirmExternalLink(command.LinkToken!.Trim(), now);
        if (linked.IsFailure)
            return linked.Error;
        return await accounts.UpdateAsync(account, account.Version, cancellationToken);
    }
}

/// <summary>Gỡ danh tính provider khỏi tài khoản của người gọi sau khi kiểm xác thực lại.</summary>
/// <param name="user">Người gọi.</param>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class UnlinkSocialLoginHandler(ICurrentUser user, IAccountRepository accounts, TimeProvider time) : ICommandHandler<UnlinkSocialLogin>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="IdentityErrors.Unauthenticated"/>, <see cref="IdentityErrors.ReauthenticationRequired"/>,
    /// <see cref="IdentityErrors.ExternalLoginNotFound"/> hoặc <see cref="IdentityErrors.LastLoginMethod"/>.</returns>
    public async ValueTask<Result> Handle(UnlinkSocialLogin command, CancellationToken cancellationToken)
    {
        if (!Guid.TryParse(user.UserId, out var accountId) || await accounts.GetForUpdateAsync(accountId, cancellationToken) is not { } account)
            return IdentityErrors.Unauthenticated;
        var fresh = Reauthentication.Check(user, account, time.GetUtcNow());
        if (fresh.IsFailure)
            return fresh;
        var unlinked = account.UnlinkExternal(command.Provider!);
        if (unlinked.IsFailure)
            return unlinked;
        return await accounts.UpdateAsync(account, account.Version, cancellationToken);
    }
}
