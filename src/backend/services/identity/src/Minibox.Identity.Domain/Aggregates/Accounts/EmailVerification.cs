using System.Security.Cryptography;
using System.Text;

namespace Minibox.Identity.Domain.Aggregates.Accounts;

/// <summary>Mã và link xác minh email đang chờ của tài khoản (bảng <c>email_verification</c>), chỉ thay đổi qua <see cref="Account"/>.
/// Chỉ lưu bản băm; một tài khoản có tối đa một cặp mã/link (gửi lại thay cặp cũ).</summary>
public sealed class EmailVerification
{
    /// <summary>Thời hạn mã/link kể từ lúc gửi (CFG-21).</summary>
    public static readonly TimeSpan Lifetime = TimeSpan.FromMinutes(10);

    /// <summary>Số lần nhập sai mã trước khi mã bị huỷ (phải gửi lại).</summary>
    public const int MaxFailedAttempts = 5;

    EmailVerification() { }

    internal EmailVerification(byte[] codeHash, byte[] tokenHash, DateTimeOffset expiresAt) => Reset(codeHash, tokenHash, expiresAt);

    /// <summary>SHA-256 của id tài khoản + mã 6 chữ số.</summary>
    public byte[] CodeHash { get; private set; } = [];

    /// <summary>SHA-256 của token trong link (256 bit ngẫu nhiên).</summary>
    public byte[] TokenHash { get; private set; } = [];

    /// <summary>Hết hạn lúc này.</summary>
    public DateTimeOffset ExpiresAt { get; private set; }

    /// <summary>Số lần nhập sai mã.</summary>
    public int FailedAttempts { get; private set; }

    /// <summary>Băm mã 6 chữ số gắn với tài khoản (cùng mã ở tài khoản khác cho bản băm khác).</summary>
    /// <param name="accountId">Tài khoản.</param>
    /// <param name="code">Mã người dùng nhập (bỏ khoảng trắng hai đầu).</param>
    /// <returns>32 byte.</returns>
    public static byte[] HashCode(Guid accountId, string code) =>
        SHA256.HashData(Encoding.UTF8.GetBytes(accountId.ToString("N") + ":" + code.Trim()));

    /// <summary>Băm token của link.</summary>
    /// <param name="token">Token base64url trong link.</param>
    /// <returns>32 byte.</returns>
    public static byte[] HashToken(string token) => SHA256.HashData(Encoding.UTF8.GetBytes(token));

    internal void Reset(byte[] codeHash, byte[] tokenHash, DateTimeOffset expiresAt)
    {
        CodeHash = codeHash;
        TokenHash = tokenHash;
        ExpiresAt = expiresAt;
        FailedAttempts = 0;
    }

    internal void Fail() => FailedAttempts++;
}

/// <summary>Mã và token thô vừa cấp, chỉ dùng để gửi email (không lưu).</summary>
/// <param name="Code">Mã 6 chữ số.</param>
/// <param name="Token">Token base64url 256 bit cho link.</param>
/// <param name="ExpiresAt">Hết hạn lúc này.</param>
public sealed record EmailVerificationSecret(string Code, string Token, DateTimeOffset ExpiresAt);
