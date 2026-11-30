using Minibox.Identity.Application.Features.Accounts.Queries.GetMyPreferences;

namespace Minibox.Identity.Application.Abstractions;

/// <summary>Cờ tính năng đăng nhập (cấu hình <c>Auth:*</c>).</summary>
/// <param name="PhoneLogin">Cho đăng nhập bằng số điện thoại; mặc định tắt đến khi OPEN-07 được quyết định (spec §3.1).</param>
public sealed record LoginFeatures(bool PhoneLogin = false);

/// <summary>Một email văn bản thuần.</summary>
/// <param name="To">Địa chỉ người nhận.</param>
/// <param name="Subject">Tiêu đề.</param>
/// <param name="Body">Nội dung văn bản thuần.</param>
public sealed record EmailMessage(string To, string Subject, string Body);

/// <summary>Cổng gửi email (spec §7.3, provider chờ OPEN-04): dev/staging dùng SMTP + Mailpit, test dùng fake.</summary>
public interface IEmailSender
{
    /// <summary>Gửi email.</summary>
    /// <param name="message">Email cần gửi.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Task hoàn tất khi máy chủ mail đã nhận.</returns>
    /// <remarks>Lỗi gửi ném exception: lệnh đang chạy rollback, khách thử lại.</remarks>
    Task SendAsync(EmailMessage message, CancellationToken cancellationToken = default);
}

/// <summary>Địa chỉ trang xác minh email của shop (cấu hình <c>Auth:EmailVerificationUrl</c>); link gửi khách = địa chỉ + <c>?token=</c>.</summary>
/// <param name="BaseUrl">URL tuyệt đối của trang xác minh, không có query.</param>
public sealed record EmailVerificationPage(string BaseUrl)
{
    /// <summary>Dựng link xác minh cho token.</summary>
    /// <param name="token">Token base64url (không cần escape).</param>
    /// <returns>Link đầy đủ.</returns>
    public string Link(string token) => $"{BaseUrl}?token={token}";
}

/// <summary>Địa chỉ trang đặt lại mật khẩu của shop (cấu hình <c>Auth:PasswordResetUrl</c>); link gửi khách = địa chỉ + <c>?token=</c>.</summary>
/// <param name="BaseUrl">URL tuyệt đối của trang đặt lại mật khẩu, không có query.</param>
public sealed record PasswordResetPage(string BaseUrl)
{
    /// <summary>Dựng link đặt lại mật khẩu cho token.</summary>
    /// <param name="token">Token base64url (không cần escape).</param>
    /// <returns>Link đầy đủ.</returns>
    public string Link(string token) => $"{BaseUrl}?token={token}";
}

/// <summary>Đọc quyền hiệu lực của tài khoản cho claim <c>perms</c> của access token (spec §3.6).</summary>
public interface IPermissionReadService
{
    /// <summary>Gom hợp các mã quyền từ mọi phân công của tài khoản theo phạm vi.</summary>
    /// <param name="accountId">Tài khoản.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Phạm vi (<c>*</c>, <c>wh:n</c>, <c>farm:n</c>) → mã quyền không trùng, sắp xếp ordinal; rỗng nếu không có phân công.</returns>
    Task<IReadOnlyDictionary<string, IReadOnlyCollection<string>>> ForAccountAsync(Guid accountId, CancellationToken cancellationToken = default);
}

/// <summary>Mã hoá secret TOTP trước khi lưu (spec §3.5).</summary>
public interface IMfaSecretProtector
{
    /// <summary>Mã hoá secret, gắn với tài khoản (chép ciphertext sang tài khoản khác thì không giải mã được).</summary>
    /// <param name="accountId">Tài khoản sở hữu.</param>
    /// <param name="secret">Secret thô.</param>
    /// <returns>Ciphertext để lưu.</returns>
    byte[] Protect(Guid accountId, byte[] secret);

    /// <summary>Giải mã secret đã lưu.</summary>
    /// <param name="accountId">Tài khoản sở hữu.</param>
    /// <param name="encrypted">Ciphertext từ <see cref="Protect"/>.</param>
    /// <returns>Secret thô.</returns>
    /// <exception cref="System.Security.Cryptography.CryptographicException">Ciphertext bị sửa hoặc thuộc tài khoản khác (lỗi dữ liệu, không phải sai mã).</exception>
    byte[] Unprotect(Guid accountId, byte[] encrypted);
}

/// <summary>Khoá ký access token đang công bố (spec §3.2).</summary>
public interface ISigningKeys
{
    /// <summary>Dựng tài liệu JWKS (RFC 7517) chỉ gồm phần công khai của các khoá đang công bố.</summary>
    /// <returns>Đối tượng <c>{"keys":[…]}</c> để serialize JSON.</returns>
    object Jwks();
}

/// <summary>Port đọc tùy chọn hiển thị của tài khoản (phía query).</summary>
public interface IAccountPreferencesReadService
{
    /// <summary>Đọc locale và múi giờ của tài khoản.</summary>
    /// <param name="accountId">Tài khoản.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Tùy chọn; <c>null</c> nếu tài khoản không tồn tại.</returns>
    Task<PreferencesDto?> GetAsync(Guid accountId, CancellationToken cancellationToken = default);
}

/// <summary>Danh tính provider xác nhận sau khi đổi code.</summary>
/// <param name="Subject">Id người dùng ổn định phía provider.</param>
/// <param name="Email">Email provider trả về, hoặc <c>null</c>.</param>
/// <param name="EmailVerified">Provider khẳng định email đã xác minh.</param>
public sealed record ExternalIdentity(string Subject, string? Email, bool EmailVerified);

/// <summary>Cổng đăng nhập xã hội (spec §3.3, §7.3): đổi authorization code + PKCE verifier lấy danh tính ở provider. Mỗi provider đang
/// bật đăng ký một bản; dev/test dùng fake, production từ chối fake.</summary>
public interface IExternalIdentityProvider
{
    /// <summary>Mã provider (<c>google</c>, <c>facebook</c>).</summary>
    string Name { get; }

    /// <summary>Đổi code lấy danh tính (code chỉ dùng được một lần).</summary>
    /// <param name="code">Authorization code provider trả cho BFF.</param>
    /// <param name="codeVerifier">PKCE code verifier BFF giữ từ lúc bắt đầu.</param>
    /// <param name="redirectUri">Redirect URI đã dùng khi xin code (provider đối chiếu).</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Danh tính; <c>null</c> khi provider từ chối hoặc không gọi được.</returns>
    Task<ExternalIdentity?> ExchangeAsync(string code, string codeVerifier, string redirectUri, CancellationToken cancellationToken = default);
}
