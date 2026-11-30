using System.Security.Cryptography;
using System.Text;

namespace Minibox.Identity.Domain.Aggregates.Accounts;

/// <summary>Link đặt lại mật khẩu đang chờ của tài khoản (bảng <c>password_reset</c>), chỉ thay đổi qua <see cref="Account"/>.
/// Chỉ lưu bản băm token; tối đa một link mỗi tài khoản (yêu cầu mới thay link cũ), dùng xong thì xoá.</summary>
public sealed class PasswordReset
{
    /// <summary>Thời hạn link kể từ lúc gửi.</summary>
    public static readonly TimeSpan Lifetime = TimeSpan.FromMinutes(30);

    PasswordReset() { }

    internal PasswordReset(byte[] tokenHash, DateTimeOffset expiresAt) => Reset(tokenHash, expiresAt);

    /// <summary>SHA-256 của token trong link (256 bit ngẫu nhiên).</summary>
    public byte[] TokenHash { get; private set; } = [];

    /// <summary>Hết hạn lúc này.</summary>
    public DateTimeOffset ExpiresAt { get; private set; }

    /// <summary>Băm token của link.</summary>
    /// <param name="token">Token base64url trong link.</param>
    /// <returns>32 byte.</returns>
    public static byte[] HashToken(string token) => SHA256.HashData(Encoding.UTF8.GetBytes(token));

    internal void Reset(byte[] tokenHash, DateTimeOffset expiresAt)
    {
        TokenHash = tokenHash;
        ExpiresAt = expiresAt;
    }
}

/// <summary>Token thô vừa cấp, chỉ dùng để gửi email (không lưu).</summary>
/// <param name="Token">Token base64url 256 bit cho link.</param>
/// <param name="ExpiresAt">Hết hạn lúc này.</param>
public sealed record PasswordResetSecret(string Token, DateTimeOffset ExpiresAt);
