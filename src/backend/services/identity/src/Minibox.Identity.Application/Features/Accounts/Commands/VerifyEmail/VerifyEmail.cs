using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Application.Features.Accounts.Commands.VerifyEmail;

/// <summary>Lệnh xác minh email bằng link (<paramref name="Token"/>) hoặc email + mã 6 chữ số (spec §3.4).</summary>
/// <param name="Email">Email đã đăng ký; cần khi xác minh bằng mã.</param>
/// <param name="Code">Mã 6 chữ số trong email.</param>
/// <param name="Token">Token trong link; có thì bỏ qua email/mã.</param>
public sealed record VerifyEmail(string? Email, string? Code, string? Token) : ICommand;

/// <summary>Kiểm có token, hoặc có cả email lẫn mã; chặn chuỗi quá dài trước khi băm/tra DB.</summary>
public sealed class VerifyEmailValidator : AbstractValidator<VerifyEmail>
{
    /// <summary>Khai báo luật.</summary>
    public VerifyEmailValidator()
    {
        RuleFor(x => x.Token).MaximumLength(64);
        RuleFor(x => x.Email).MaximumLength(320);
        RuleFor(x => x.Code).MaximumLength(16);
        RuleFor(x => x).Must(x => !string.IsNullOrWhiteSpace(x.Token) || (!string.IsNullOrWhiteSpace(x.Email) && !string.IsNullOrWhiteSpace(x.Code)))
            .WithName("token").WithMessage("Cần token của link, hoặc email kèm mã.");
    }
}

/// <summary>Đặt <c>email_verified_at</c> khi mã/link đúng và còn hạn; Unit of Work ghi audit <see cref="EmailVerified"/>.</summary>
/// <param name="accounts">Repository tài khoản.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class VerifyEmailHandler(IAccountRepository accounts, TimeProvider time) : ICommandHandler<VerifyEmail>
{
    /// <inheritdoc/>
    /// <returns>Thành công (kể cả khi email đã xác minh từ trước); lỗi <see cref="IdentityErrors.InvalidEmailVerification"/> khi sai,
    /// hết hạn, không có mã chờ hoặc không có tài khoản (cùng lỗi, không lộ tài khoản tồn tại).</returns>
    /// <remarks>Khoá dòng tài khoản để lần nhập song song đếm sai tuần tự; sai vẫn commit bộ đếm (<see cref="Error.WithCommit"/>).</remarks>
    public async ValueTask<Result> Handle(VerifyEmail command, CancellationToken cancellationToken)
    {
        var token = string.IsNullOrWhiteSpace(command.Token) ? null : command.Token.Trim();
        var id = token is not null
            ? await accounts.FindIdByEmailVerificationTokenAsync(EmailVerification.HashToken(token), cancellationToken)
            : (await accounts.FindByLoginAsync(Account.NormalizeLogin(command.Email), cancellationToken))?.Id;
        if (id is null || await accounts.GetForUpdateAsync(id.Value, cancellationToken) is not { } account
            || (token is null && account.Email != Account.NormalizeLogin(command.Email)))    // email trùng username người khác
            return IdentityErrors.InvalidEmailVerification;

        var verified = account.VerifyEmail(command.Code, token, time.GetUtcNow());
        if (await accounts.UpdateAsync(account, account.Version, cancellationToken) is { IsFailure: true } conflict)
            return conflict;
        return verified.IsSuccess ? verified : verified.Error.WithCommit();
    }
}
