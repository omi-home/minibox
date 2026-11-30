using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Application.Features.Accounts.Commands.RegisterCustomer;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Aggregates.LoginThrottles;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Application.Features.Accounts.Commands.ResendEmailVerification;

/// <summary>Lệnh gửi lại mã/link xác minh email (cặp mới thay cặp cũ, hạn 10 phút tính lại).</summary>
/// <param name="Email">Email đã đăng ký.</param>
/// <param name="Ip">IP người gọi do BFF chuyển tiếp.</param>
public sealed record ResendEmailVerification(string? Email, string? Ip) : ICommand;

/// <summary>Kiểm IP và độ dài email.</summary>
public sealed class ResendEmailVerificationValidator : AbstractValidator<ResendEmailVerification>
{
    /// <summary>Khai báo luật.</summary>
    public ResendEmailVerificationValidator()
    {
        RuleFor(x => x.Email).NotEmpty().MaximumLength(320);
        RuleFor(x => x.Ip).NotEmpty().Must(ip => System.Net.IPAddress.TryParse(ip, out _)).WithMessage("IP không hợp lệ.");
    }
}

/// <summary>Cấp lại và gửi mã xác minh, giới hạn theo email và theo IP (chung bộ đếm với đăng ký).</summary>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="throttles">Bộ đếm.</param>
/// <param name="mail">Cấp và gửi mã xác minh email.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class ResendEmailVerificationHandler(IAccountRepository accounts, ILoginThrottleRepository throttles, EmailVerificationMail mail,
    TimeProvider time) : ICommandHandler<ResendEmailVerification>
{
    /// <summary>Số lần gửi (tính cả lần gửi lúc đăng ký thì là số lần gửi lại) mỗi email trong <see cref="LoginThrottle.Window"/> trước khi khóa tạm.</summary>
    public const int EmailThreshold = 5;

    /// <inheritdoc/>
    /// <returns>Thành công cả khi email không có tài khoản hoặc đã xác minh (không gửi gì, không lộ tồn tại);
    /// lỗi <see cref="IdentityErrors.EmailVerificationThrottled"/> khi email hoặc IP đang bị khóa tạm.</returns>
    public async ValueTask<Result> Handle(ResendEmailVerification command, CancellationToken cancellationToken)
    {
        var now = time.GetUtcNow();
        var email = Account.NormalizeLogin(command.Email);
        // Thứ tự khoá: định danh trước, IP sau (như đăng nhập) để không deadlock.
        var (emailKey, ipKey) = (LoginThrottle.VerifyEmailKey(email), LoginThrottle.RegisterKey(command.Ip!));
        var emailThrottle = await throttles.LockAsync(emailKey, cancellationToken);
        var ipThrottle = await throttles.LockAsync(ipKey, cancellationToken);
        if (emailThrottle?.IsLocked(now) == true || ipThrottle?.IsLocked(now) == true)
            return IdentityErrors.EmailVerificationThrottled;
        await throttles.RecordFailureAsync(emailThrottle, emailKey, EmailThreshold, now, cancellationToken);
        await throttles.RecordFailureAsync(ipThrottle, ipKey, RegisterCustomerHandler.IpThreshold, now, cancellationToken);

        if (await accounts.FindByLoginAsync(email, cancellationToken) is not { } found || found.Email != email
            || await accounts.GetForUpdateAsync(found.Id, cancellationToken) is not { } account || mail.Issue(account) is not { } secret)
            return Result.Success();
        if (await accounts.UpdateAsync(account, account.Version, cancellationToken) is { IsFailure: true } conflict)
            return conflict;
        await mail.SendAsync(email, secret, cancellationToken);
        return Result.Success();
    }
}
