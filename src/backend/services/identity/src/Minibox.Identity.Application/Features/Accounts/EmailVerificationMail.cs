using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Domain.Aggregates.Accounts;

namespace Minibox.Identity.Application.Features.Accounts;

/// <summary>Cấp mã/link xác minh email cho tài khoản và gửi qua <see cref="IEmailSender"/> (dùng chung cho đăng ký và gửi lại).</summary>
/// <param name="sender">Cổng email.</param>
/// <param name="page">Trang xác minh của shop.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class EmailVerificationMail(IEmailSender sender, EmailVerificationPage page, TimeProvider time)
{
    /// <summary>Cấp cặp mã/link mới trên tài khoản (chưa ghi DB) để người gọi lưu rồi mới <see cref="SendAsync"/>.</summary>
    /// <param name="account">Tài khoản có email chưa xác minh.</param>
    /// <returns>Mã và token thô; <c>null</c> khi tài khoản không có email hoặc đã xác minh.</returns>
    public EmailVerificationSecret? Issue(Account account) =>
        account.IssueEmailVerification(time.GetUtcNow()) is { IsSuccess: true } issued ? issued.Value : null;

    /// <summary>Gửi email chứa mã 6 chữ số và link xác minh.</summary>
    /// <param name="email">Email đã chuẩn hoá của tài khoản.</param>
    /// <param name="secret">Mã/token vừa cấp bằng <see cref="Issue"/>.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Task hoàn tất khi máy chủ mail đã nhận.</returns>
    /// <remarks>Gọi sau khi đã ghi tài khoản (lỗi ràng buộc lộ ra trước khi gửi); lỗi gửi làm lệnh rollback.</remarks>
    public Task SendAsync(string email, EmailVerificationSecret secret, CancellationToken cancellationToken) =>
        sender.SendAsync(new EmailMessage(email, $"Mã xác minh Minibox: {secret.Code}",
            $"""
            Mã xác minh email của bạn: {secret.Code}

            Hoặc mở link: {page.Link(secret.Token)}

            Mã và link hết hạn sau {(int)EmailVerification.Lifetime.TotalMinutes} phút. Nếu bạn không đăng ký Minibox, hãy bỏ qua email này.
            """), cancellationToken);
}
