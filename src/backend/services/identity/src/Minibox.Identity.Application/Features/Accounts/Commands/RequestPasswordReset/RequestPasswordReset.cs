using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Application.Features.Accounts.Commands.RegisterCustomer;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Aggregates.LoginThrottles;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Application.Features.Accounts.Commands.RequestPasswordReset;

/// <summary>Lệnh quên mật khẩu: gửi link đặt lại tới email của tài khoản (link mới thay link cũ).</summary>
/// <param name="Email">Email đã đăng ký.</param>
/// <param name="Ip">IP người gọi do BFF chuyển tiếp.</param>
public sealed record RequestPasswordReset(string? Email, string? Ip) : ICommand;

/// <summary>Kiểm IP và độ dài email.</summary>
public sealed class RequestPasswordResetValidator : AbstractValidator<RequestPasswordReset>
{
    /// <summary>Khai báo luật.</summary>
    public RequestPasswordResetValidator()
    {
        RuleFor(x => x.Email).NotEmpty().MaximumLength(320);
        RuleFor(x => x.Ip).NotEmpty().Must(ip => System.Net.IPAddress.TryParse(ip, out _)).WithMessage("IP không hợp lệ.");
    }
}

/// <summary>Cấp và gửi link đặt lại mật khẩu, giới hạn theo email và theo IP (chung bộ đếm IP với đăng ký).</summary>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="throttles">Bộ đếm.</param>
/// <param name="sender">Cổng email.</param>
/// <param name="page">Trang đặt lại mật khẩu của shop.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class RequestPasswordResetHandler(IAccountRepository accounts, ILoginThrottleRepository throttles, IEmailSender sender,
    PasswordResetPage page, TimeProvider time) : ICommandHandler<RequestPasswordReset>
{
    /// <summary>Số lần yêu cầu mỗi email trong <see cref="LoginThrottle.Window"/> trước khi khóa tạm.</summary>
    public const int EmailThreshold = 5;

    /// <inheritdoc/>
    /// <returns>Thành công cả khi email không có tài khoản (không gửi gì, không lộ tồn tại);
    /// lỗi <see cref="IdentityErrors.PasswordResetThrottled"/> khi email hoặc IP đang bị khóa tạm.</returns>
    /// <remarks>Email gửi trước commit: lỗi gửi làm lệnh rollback (link không được lưu), khách thử lại.</remarks>
    public async ValueTask<Result> Handle(RequestPasswordReset command, CancellationToken cancellationToken)
    {
        var now = time.GetUtcNow();
        var email = Account.NormalizeLogin(command.Email);
        // Thứ tự khoá: định danh trước, IP sau (như đăng nhập) để không deadlock.
        var (emailKey, ipKey) = (LoginThrottle.PasswordResetKey(email), LoginThrottle.RegisterKey(command.Ip!));
        var emailThrottle = await throttles.LockAsync(emailKey, cancellationToken);
        var ipThrottle = await throttles.LockAsync(ipKey, cancellationToken);
        if (emailThrottle?.IsLocked(now) == true || ipThrottle?.IsLocked(now) == true)
            return IdentityErrors.PasswordResetThrottled;
        await throttles.RecordFailureAsync(emailThrottle, emailKey, EmailThreshold, now, cancellationToken);
        await throttles.RecordFailureAsync(ipThrottle, ipKey, RegisterCustomerHandler.IpThreshold, now, cancellationToken);

        if (await accounts.FindByLoginAsync(email, cancellationToken) is not { } found || found.Email != email
            || await accounts.GetForUpdateAsync(found.Id, cancellationToken) is not { } account || account.IssuePasswordReset(now) is not { } secret)
            return Result.Success();
        if (await accounts.UpdateAsync(account, account.Version, cancellationToken) is { IsFailure: true } conflict)
            return conflict;
        await sender.SendAsync(new EmailMessage(email, "Đặt lại mật khẩu Minibox",
            $"""
            Mở link để đặt lại mật khẩu: {page.Link(secret.Token)}

            Link dùng được một lần và hết hạn sau {(int)PasswordReset.Lifetime.TotalMinutes} phút. Đặt lại mật khẩu sẽ đăng xuất mọi thiết bị.
            Nếu bạn không yêu cầu, hãy bỏ qua email này: mật khẩu hiện tại vẫn giữ nguyên.
            """), cancellationToken);
        return Result.Success();
    }
}
