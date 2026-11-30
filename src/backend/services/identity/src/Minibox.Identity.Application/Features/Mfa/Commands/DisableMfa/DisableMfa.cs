using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Application.Features.Mfa.Commands.DisableMfa;

/// <summary>Lệnh khách tự tắt MFA; endpoint đòi xác thực lại (MFA trong 5 phút) trước khi gửi lệnh.</summary>
public sealed record DisableMfa : ICommand;

/// <summary>Xoá secret TOTP và mã khôi phục của người gọi.</summary>
/// <param name="user">Người gọi.</param>
/// <param name="accounts">Repository tài khoản.</param>
public sealed class DisableMfaHandler(ICurrentUser user, IAccountRepository accounts) : ICommandHandler<DisableMfa>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="IdentityErrors.Unauthenticated"/>, <see cref="IdentityErrors.MfaNotEnrolled"/> hoặc
    /// <see cref="IdentityErrors.MfaRequiredForStaff"/>.</returns>
    public async ValueTask<Result> Handle(DisableMfa command, CancellationToken cancellationToken)
    {
        if (!Guid.TryParse(user.UserId, out var accountId))
            return IdentityErrors.Unauthenticated;
        var account = await accounts.GetForUpdateAsync(accountId, cancellationToken);
        if (account is null)
            return IdentityErrors.MfaNotEnrolled;
        var disabled = account.DisableMfa();
        if (disabled.IsFailure)
            return disabled.Error;
        await accounts.UpdateAsync(account, account.Version, cancellationToken);
        return Result.Success();
    }
}
