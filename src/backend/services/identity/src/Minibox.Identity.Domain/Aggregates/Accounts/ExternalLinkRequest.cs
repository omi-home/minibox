using System.Security.Cryptography;
using System.Text;

namespace Minibox.Identity.Domain.Aggregates.Accounts;

/// <summary>Yêu cầu liên kết danh tính Google/Facebook đang chờ xác minh (bảng <c>external_link_request</c>, spec §3.3): provider trả email
/// trùng tài khoản có sẵn nên không tự gộp; chủ tài khoản phải đăng nhập tài khoản đó hoặc nhập mã gửi tới email của nó. Tối đa một yêu cầu
/// mỗi tài khoản (yêu cầu mới thay yêu cầu cũ), chỉ lưu bản băm token/mã, dùng xong thì xoá. Chỉ thay đổi qua <see cref="Account"/>.</summary>
public sealed class ExternalLinkRequest
{
    /// <summary>Thời hạn yêu cầu (và mã email) kể từ lần đăng nhập xã hội bị từ chối.</summary>
    public static readonly TimeSpan Lifetime = TimeSpan.FromMinutes(10);

    /// <summary>Số lần nhập sai mã trước khi yêu cầu bị huỷ (phải đăng nhập xã hội lại).</summary>
    public const int MaxFailedAttempts = 5;

    /// <summary>Số lần gửi mã tối đa cho một yêu cầu (chặn dò mã bằng cách gửi lại liên tục).</summary>
    public const int MaxCodesSent = 5;

    ExternalLinkRequest() { }

    internal ExternalLinkRequest(string provider, string subject, byte[] tokenHash, DateTimeOffset expiresAt) =>
        Reset(provider, subject, tokenHash, expiresAt);

    /// <summary>Provider của danh tính chờ liên kết.</summary>
    public string Provider { get; private set; } = "";

    /// <summary>Id người dùng phía provider.</summary>
    public string Subject { get; private set; } = "";

    /// <summary>SHA-256 của link token (256 bit ngẫu nhiên) BFF giữ trong cookie.</summary>
    public byte[] TokenHash { get; private set; } = [];

    /// <summary>SHA-256 của id tài khoản + mã 6 chữ số đã gửi gần nhất; <c>null</c> khi chưa gửi mã.</summary>
    public byte[]? CodeHash { get; private set; }

    /// <summary>Hết hạn lúc này.</summary>
    public DateTimeOffset ExpiresAt { get; private set; }

    /// <summary>Số lần nhập sai mã.</summary>
    public int FailedAttempts { get; private set; }

    /// <summary>Số lần đã gửi mã.</summary>
    public int CodesSent { get; private set; }

    /// <summary>Băm link token.</summary>
    /// <param name="token">Token base64url.</param>
    /// <returns>32 byte.</returns>
    public static byte[] HashToken(string token) => SHA256.HashData(Encoding.UTF8.GetBytes(token));

    internal bool Matches(string token, DateTimeOffset now) =>
        ExpiresAt > now && CryptographicOperations.FixedTimeEquals(HashToken(token), TokenHash);

    internal void Reset(string provider, string subject, byte[] tokenHash, DateTimeOffset expiresAt)
    {
        Provider = provider;
        Subject = subject;
        TokenHash = tokenHash;
        ExpiresAt = expiresAt;
        CodeHash = null;
        FailedAttempts = 0;
        CodesSent = 0;
    }

    internal void IssueCode(byte[] codeHash)
    {
        CodeHash = codeHash;
        CodesSent++;
    }

    internal void Fail() => FailedAttempts++;
}
