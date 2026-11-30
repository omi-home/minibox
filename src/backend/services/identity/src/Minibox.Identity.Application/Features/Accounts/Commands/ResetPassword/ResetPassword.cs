using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Application.Features.Accounts.Commands.ResetPassword;

/// <summary>Lệnh đặt mật khẩu mới bằng token của link đặt lại (spec §3.1).</summary>
/// <param name="Token">Token trong link.</param>
/// <param name="Password">Mật khẩu mới (tối thiểu 10 ký tự, không thuộc danh sách phổ biến).</param>
public sealed record ResetPassword(string? Token, string? Password) : ICommand;

/// <summary>Kiểm có token, chặn token quá dài trước khi băm/tra DB.</summary>
public sealed class ResetPasswordValidator : AbstractValidator<ResetPassword>
{
    /// <summary>Khai báo luật.</summary>
    public ResetPasswordValidator() => RuleFor(x => x.Token).NotEmpty().MaximumLength(64);
}

/// <summary>Thay mật khẩu, xoá link (dùng một lần) và thu hồi mọi refresh token của tài khoản; Unit of Work ghi audit
/// <see cref="PasswordResetCompleted"/>.</summary>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="tokens">Repository refresh token.</param>
/// <param name="hasher">Băm Argon2id.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class ResetPasswordHandler(IAccountRepository accounts, IRefreshTokenRepository tokens, IPasswordHasher hasher, TimeProvider time)
    : ICommandHandler<ResetPassword>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi mật khẩu yếu (<see cref="IdentityErrors.PasswordTooShort"/>…, link vẫn dùng được) hoặc
    /// <see cref="IdentityErrors.InvalidPasswordReset"/> khi link sai, hết hạn, đã dùng hoặc không có tài khoản.</returns>
    /// <remarks>Khoá dòng tài khoản: hai lệnh song song cùng link chỉ một lệnh thành công.</remarks>
    public async ValueTask<Result> Handle(ResetPassword command, CancellationToken cancellationToken)
    {
        if (PasswordPolicy.Validate(command.Password) is { IsFailure: true } weak)
            return weak.Error;
        var token = command.Token!.Trim();
        if (await accounts.FindIdByPasswordResetTokenAsync(PasswordReset.HashToken(token), cancellationToken) is not { } id
            || await accounts.GetForUpdateAsync(id, cancellationToken) is not { } account)
            return IdentityErrors.InvalidPasswordReset;

        var now = time.GetUtcNow();
        if (account.ResetPassword(token, hasher.Hash(command.Password!), now) is { IsFailure: true } invalid)
            return invalid.Error;
        if (await accounts.UpdateAsync(account, account.Version, cancellationToken) is { IsFailure: true } conflict)
            return conflict;
        await tokens.RevokeAccountAsync(account.Id, now, cancellationToken);
        return Result.Success();
    }
}
