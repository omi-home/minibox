using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Aggregates.LoginThrottles;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Application.Features.Accounts.Commands.RegisterCustomer;

/// <summary>Lệnh khách tự đăng ký tài khoản bằng email và/hoặc username (spec §3.1).</summary>
/// <param name="Email">Email; cần ít nhất một trong email/username.</param>
/// <param name="Username">Username.</param>
/// <param name="Password">Mật khẩu (tối thiểu 10 ký tự, không thuộc danh sách phổ biến).</param>
/// <param name="Ip">IP người gọi do BFF chuyển tiếp (giới hạn tốc độ).</param>
public sealed record RegisterCustomer(string? Email, string? Username, string? Password, string? Ip) : ICommand;

/// <summary>Kiểm IP.</summary>
public sealed class RegisterCustomerValidator : AbstractValidator<RegisterCustomer>
{
    /// <summary>Khai báo luật: IP hợp lệ.</summary>
    public RegisterCustomerValidator() =>
        RuleFor(x => x.Ip).NotEmpty().Must(ip => System.Net.IPAddress.TryParse(ip, out _)).WithMessage("IP không hợp lệ.");
}

/// <summary>Tạo tài khoản <c>customer</c> chưa xác minh và gửi mã/link xác minh tới email (nếu có); Unit of Work ghi audit và phát
/// <c>identity.AccountRegistered.v1</c> qua outbox.</summary>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="throttles">Bộ đếm theo IP.</param>
/// <param name="hasher">Băm Argon2id.</param>
/// <param name="mail">Cấp và gửi mã xác minh email.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class RegisterCustomerHandler(IAccountRepository accounts, ILoginThrottleRepository throttles, IPasswordHasher hasher,
    EmailVerificationMail mail, TimeProvider time)
    : ICommandHandler<RegisterCustomer>
{
    /// <summary>Số lượt đăng ký mỗi IP trong <see cref="LoginThrottle.Window"/> trước khi bị khóa tạm (tăng dần).</summary>
    // ponytail: đếm theo IP nên NAT dùng chung bị chặn sớm; nâng ngưỡng hoặc thêm CAPTCHA ở BFF nếu gặp thật.
    public const int IpThreshold = 10;

    /// <inheritdoc/>
    /// <returns>Thành công cả khi email/username đã có (không tạo, không đổi gì — không tiết lộ tài khoản tồn tại);
    /// lỗi dữ liệu vào (<see cref="IdentityErrors.PasswordTooShort"/>, <see cref="IdentityErrors.InvalidEmail"/>…) hoặc <see cref="IdentityErrors.RegisterThrottled"/>.</returns>
    /// <remarks>Hai lệnh song song cùng email vỡ unique <c>account.email</c> ở commit (500), không tạo trùng.</remarks>
    public async ValueTask<Result> Handle(RegisterCustomer command, CancellationToken cancellationToken)
    {
        if (PasswordPolicy.Validate(command.Password) is { IsFailure: true } weak)
            return weak.Error;
        var registered = Account.Register(AccountKind.Customer, command.Email, command.Username, null);
        if (registered.IsFailure)
            return registered.Error;

        var now = time.GetUtcNow();
        var key = LoginThrottle.RegisterKey(command.Ip!);
        var throttle = await throttles.LockAsync(key, cancellationToken);
        if (throttle?.IsLocked(now) == true)
            return IdentityErrors.RegisterThrottled;
        await throttles.RecordFailureAsync(throttle, key, IpThreshold, now, cancellationToken);

        // Băm trước khi tra trùng: thời gian phản hồi như nhau dù tài khoản đã có.
        var account = registered.Value;
        account.Rehash(hasher.Hash(command.Password!));
        if ((account.Email is { } email && await accounts.FindByLoginAsync(email, cancellationToken) is not null)
            || (account.Username is { } username && await accounts.FindByLoginAsync(username, cancellationToken) is not null))
            return Result.Success();
        var secret = mail.Issue(account);
        await accounts.AddAsync(account, cancellationToken);
        if (secret is not null)
            await mail.SendAsync(account.Email!, secret, cancellationToken);
        return Result.Success();
    }
}
