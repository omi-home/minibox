using System.Collections.Concurrent;
using System.Net.Mail;
using Minibox.Identity.Application.Abstractions;

namespace Minibox.Identity.Infrastructure.Integrations.Email;

/// <summary>Gửi email qua SMTP không xác thực (dev/staging: Mailpit), dùng <see cref="SmtpClient"/> của .NET.</summary>
/// <param name="host">Máy chủ SMTP.</param>
/// <param name="port">Cổng SMTP.</param>
/// <param name="from">Địa chỉ gửi, ví dụ <c>Minibox &lt;no-reply@minibox.local&gt;</c>.</param>
/// <remarks>ponytail: không TLS/xác thực, đủ cho Mailpit; thêm khi chọn provider thật (OPEN-04).</remarks>
public sealed class SmtpEmailSender(string host, int port, string from) : IEmailSender
{
    /// <inheritdoc/>
    public async Task SendAsync(EmailMessage message, CancellationToken cancellationToken = default)
    {
        using var client = new SmtpClient(host, port) { Timeout = 10_000 };
        using var mail = new MailMessage(from, message.To, message.Subject, message.Body);
        await client.SendMailAsync(mail, cancellationToken);
    }
}

/// <summary>Fake cho test: giữ email trong bộ nhớ, không gửi đi. Production từ chối khởi động với fake (spec §7.3).</summary>
public sealed class FakeEmailSender : IEmailSender
{
    /// <summary>Email đã "gửi", theo thứ tự.</summary>
    public ConcurrentQueue<EmailMessage> Sent { get; } = new();

    /// <inheritdoc/>
    public Task SendAsync(EmailMessage message, CancellationToken cancellationToken = default)
    {
        Sent.Enqueue(message);
        return Task.CompletedTask;
    }
}
