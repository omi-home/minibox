using System.Net.Mail;
using System.Security.Cryptography;
using System.Text.RegularExpressions;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Domain.Aggregates.Roles;
using Minibox.Identity.Domain.Errors;

namespace Minibox.Identity.Domain.Aggregates.Accounts;

/// <summary>Tài khoản khách hoặc nhân viên (spec §3.1), gồm MFA TOTP, mã khôi phục và phân công vai trò (spec §3.5, §3.6).</summary>
/// <remarks>Thay đổi MFA/phân công phải nạp tài khoản bằng <c>GetForUpdateAsync</c> (khoá dòng) để hai request song song không chồng nhau.</remarks>
public sealed partial class Account : AggregateRoot<Guid>
{
    readonly List<RecoveryCode> _recoveryCodes = [];
    readonly List<RoleAssignment> _assignments = [];
    readonly List<ExternalLogin> _externalLogins = [];

    Account(Guid id, AccountKind kind, string? email, string? username, string? passwordHash) : base(id)
    {
        Kind = kind;
        Email = email;
        Username = username;
        PasswordHash = passwordHash;
    }

    /// <summary>Loại tài khoản.</summary>
    public AccountKind Kind { get; private set; }

    /// <summary>Email đã chuẩn hoá chữ thường, hoặc <c>null</c>.</summary>
    public string? Email { get; private set; }

    /// <summary>Username đã chuẩn hoá chữ thường, hoặc <c>null</c>.</summary>
    public string? Username { get; private set; }

    /// <summary>Chuỗi PHC Argon2id; <c>null</c> khi tài khoản chỉ đăng nhập xã hội.</summary>
    public string? PasswordHash { get; private set; }

    /// <summary>Thời điểm xác minh email (UTC); <c>null</c> = chưa xác minh (tài khoản mới đăng ký).</summary>
    public DateTimeOffset? EmailVerifiedAt { get; private set; }

    /// <summary>Múi giờ mặc định của tài khoản mới (spec §6.6).</summary>
    public const string DefaultTimeZone = "Asia/Ho_Chi_Minh";

    /// <summary>Locale BCP 47 người dùng chọn (chữ thường phần ngôn ngữ), hoặc <c>null</c> khi chưa chọn.</summary>
    public string? Locale { get; private set; }

    /// <summary>Múi giờ IANA để hiển thị giờ.</summary>
    public string TimeZone { get; private set; } = DefaultTimeZone;

    /// <summary>Phiên bản lúc nạp (optimistic concurrency).</summary>
    public long Version { get; private set; }

    /// <summary>Secret TOTP (đang chờ xác nhận hoặc đã bật), hoặc <c>null</c> nếu chưa đăng ký.</summary>
    public MfaTotp? Mfa { get; private set; }

    /// <summary>Mã khôi phục của lần bật MFA gần nhất (chỉ bản băm).</summary>
    public IReadOnlyList<RecoveryCode> RecoveryCodes => _recoveryCodes;

    /// <summary>Mã/link xác minh email đang chờ, hoặc <c>null</c>.</summary>
    public EmailVerification? EmailVerification { get; private set; }

    /// <summary>Link đặt lại mật khẩu đang chờ, hoặc <c>null</c>.</summary>
    public PasswordReset? PasswordReset { get; private set; }

    /// <summary>Yêu cầu liên kết danh tính Google/Facebook đang chờ xác minh, hoặc <c>null</c>.</summary>
    public ExternalLinkRequest? ExternalLinkRequest { get; private set; }

    /// <summary>Phân công vai trò theo phạm vi.</summary>
    public IReadOnlyList<RoleAssignment> Assignments => _assignments;

    /// <summary>Danh tính Google/Facebook đã liên kết.</summary>
    public IReadOnlyList<ExternalLogin> ExternalLogins => _externalLogins;

    /// <summary>Nhãn hiển thị trong authenticator: email, không có thì username.</summary>
    public string Label => Email ?? Username ?? Id.ToString();

    /// <summary>MFA đã xác nhận.</summary>
    public bool HasMfa => Mfa is { ConfirmedAt: not null };

    /// <summary>Đã bắt đầu đăng ký MFA nhưng chưa xác nhận.</summary>
    public bool HasPendingMfa => Mfa is { ConfirmedAt: null };

    /// <summary>Tạo tài khoản mới với Id UUIDv7.</summary>
    /// <param name="kind">Khách hay nhân viên.</param>
    /// <param name="email">Email (bỏ khoảng trắng hai đầu, chữ thường); rỗng coi như không có.</param>
    /// <param name="username">Username 3–50 ký tự <c>a-z 0-9 . _ -</c> (không phân biệt hoa thường); rỗng coi như không có.</param>
    /// <param name="passwordHash">Bản băm do <c>IPasswordHasher</c> sinh (mật khẩu đã qua <see cref="PasswordPolicy"/>), hoặc <c>null</c>.</param>
    /// <returns>Tài khoản kèm domain event <see cref="AccountRegistered"/>; lỗi <see cref="IdentityErrors.LoginRequired"/>,
    /// <see cref="IdentityErrors.InvalidEmail"/> hoặc <see cref="IdentityErrors.InvalidUsername"/>.</returns>
    /// <remarks>Trùng email/username do ràng buộc UNIQUE của DB chặn.</remarks>
    public static Result<Account> Register(AccountKind kind, string? email, string? username, string? passwordHash)
    {
        email = Normalize(email);
        username = Normalize(username);
        if (email is null && username is null)
            return IdentityErrors.LoginRequired;
        if (email is not null && !(MailAddress.TryCreate(email, out var mail) && mail.Address == email))
            return IdentityErrors.InvalidEmail;
        if (username is not null && (!UsernamePattern().IsMatch(username) || IsPhoneLike(username)))
            return IdentityErrors.InvalidUsername;
        var account = new Account(Guid.CreateVersion7(), kind, email, username, passwordHash);
        account.Raise(new AccountRegistered(account.Id, kind));
        return account;
    }

    /// <summary>Tạo tài khoản khách từ lần đăng nhập Google/Facebook đầu tiên: không mật khẩu, email đã xác minh (provider đã xác minh).</summary>
    /// <param name="provider">Mã provider trong <see cref="ExternalLogin.Providers"/>.</param>
    /// <param name="subject">Id người dùng phía provider, không rỗng.</param>
    /// <param name="email">Email provider trả về và đã xác minh.</param>
    /// <param name="now">Thời điểm tạo, ghi làm thời điểm xác minh email.</param>
    /// <returns>Tài khoản kèm <see cref="AccountRegistered"/>; lỗi <see cref="IdentityErrors.InvalidEmail"/>.</returns>
    /// <exception cref="ArgumentException">Provider lạ hoặc subject rỗng (lỗi lập trình: handler đã chọn provider).</exception>
    /// <remarks>Người gọi phải kiểm trước email chưa thuộc tài khoản nào: trùng email không tự gộp (spec §3.3).</remarks>
    public static Result<Account> RegisterExternal(string provider, string subject, string email, DateTimeOffset now)
    {
        if (!ExternalLogin.Providers.Contains(provider) || string.IsNullOrEmpty(subject))
            throw new ArgumentException("Provider hoặc subject không hợp lệ.");
        var registered = Register(AccountKind.Customer, email, null, null);
        if (registered.IsFailure)
            return registered.Error;
        var account = registered.Value;
        account.EmailVerifiedAt = now;
        account._externalLogins.Add(new ExternalLogin(provider, subject));
        return account;
    }

    /// <summary>Ghi yêu cầu liên kết danh tính provider có email trùng tài khoản này (thay yêu cầu cũ); hết hạn sau
    /// <see cref="Accounts.ExternalLinkRequest.Lifetime"/>.</summary>
    /// <param name="provider">Mã provider trong <see cref="ExternalLogin.Providers"/>.</param>
    /// <param name="subject">Id người dùng phía provider, không rỗng.</param>
    /// <param name="now">Thời điểm yêu cầu.</param>
    /// <returns>Link token thô để BFF giữ (chỉ lưu bản băm).</returns>
    /// <exception cref="ArgumentException">Provider lạ hoặc subject rỗng (lỗi lập trình).</exception>
    /// <remarks>Không liên kết gì: phải xác minh bằng <see cref="ConfirmExternalLink"/> hoặc <see cref="ConfirmExternalLinkByCode"/> (spec §3.3).</remarks>
    public string RequestExternalLink(string provider, string subject, DateTimeOffset now)
    {
        if (!ExternalLogin.Providers.Contains(provider) || string.IsNullOrEmpty(subject))
            throw new ArgumentException("Provider hoặc subject không hợp lệ.");
        var token = NewToken();
        var (hash, expiresAt) = (Accounts.ExternalLinkRequest.HashToken(token), now + Accounts.ExternalLinkRequest.Lifetime);
        if (ExternalLinkRequest is null)
            ExternalLinkRequest = new ExternalLinkRequest(provider, subject, hash, expiresAt);
        else
            ExternalLinkRequest.Reset(provider, subject, hash, expiresAt);
        return token;
    }

    /// <summary>Cấp mã 6 chữ số mới (thay mã cũ) để gửi tới email của tài khoản, xác minh yêu cầu liên kết.</summary>
    /// <param name="token">Link token của yêu cầu.</param>
    /// <param name="now">Thời điểm cấp.</param>
    /// <returns>Mã thô để gửi email; lỗi <see cref="IdentityErrors.InvalidSocialLink"/> khi token sai/hết hạn hoặc tài khoản không có email,
    /// <see cref="IdentityErrors.SocialLinkCodeThrottled"/> khi đã gửi <see cref="Accounts.ExternalLinkRequest.MaxCodesSent"/> lần.</returns>
    public Result<string> IssueExternalLinkCode(string token, DateTimeOffset now)
    {
        if (Email is null || ExternalLinkRequest is not { } pending || !pending.Matches(token, now))
            return IdentityErrors.InvalidSocialLink;
        if (pending.CodesSent >= Accounts.ExternalLinkRequest.MaxCodesSent)
            return IdentityErrors.SocialLinkCodeThrottled;
        var code = RandomNumberGenerator.GetInt32(0, 1_000_000).ToString("D6", System.Globalization.CultureInfo.InvariantCulture);
        pending.IssueCode(Accounts.EmailVerification.HashCode(Id, code));
        return code;
    }

    /// <summary>Liên kết danh tính đang chờ khi mã gửi tới email của tài khoản đúng.</summary>
    /// <param name="token">Link token của yêu cầu.</param>
    /// <param name="code">Mã người dùng nhập.</param>
    /// <param name="now">Thời điểm kiểm.</param>
    /// <returns>Provider vừa liên kết (kèm <see cref="ExternalLoginLinked"/>); lỗi <see cref="IdentityErrors.InvalidSocialLink"/> khi token
    /// hoặc mã sai, hết hạn, chưa gửi mã.</returns>
    /// <remarks>Sai mã thì tăng bộ đếm, tới <see cref="Accounts.ExternalLinkRequest.MaxFailedAttempts"/> thì huỷ yêu cầu: người gọi phải
    /// commit dù trả lỗi. Tài khoản chưa xác minh email thì thành đã xác minh và bị xoá mật khẩu (chống chiếm trước): người gọi phải thu
    /// hồi mọi refresh token của tài khoản khi <see cref="EmailVerifiedAt"/> trước đó là <c>null</c>.</remarks>
    public Result<string> ConfirmExternalLinkByCode(string token, string? code, DateTimeOffset now)
    {
        if (ExternalLinkRequest is not { CodeHash: { } codeHash } pending || !pending.Matches(token, now))
            return IdentityErrors.InvalidSocialLink;
        if (code is not { Length: > 0 } || !CryptographicOperations.FixedTimeEquals(Accounts.EmailVerification.HashCode(Id, code), codeHash))
        {
            pending.Fail();
            if (pending.FailedAttempts >= Accounts.ExternalLinkRequest.MaxFailedAttempts)
                ExternalLinkRequest = null;
            return IdentityErrors.InvalidSocialLink;
        }
        // Mã tới được email chứng minh sở hữu email: tài khoản chưa xác minh (có thể do người khác đăng ký trước bằng email này) thành
        // đã xác minh và mất mật khẩu đặt trước, như đặt lại mật khẩu (chống chiếm trước tài khoản).
        if (EmailVerifiedAt is null)
        {
            EmailVerifiedAt = now;
            EmailVerification = null;
            PasswordReset = null;
            PasswordHash = null;
            Raise(new EmailVerified(Id));
        }
        return Link(pending);
    }

    /// <summary>Liên kết danh tính đang chờ cho chủ tài khoản vừa đăng nhập lại tài khoản này.</summary>
    /// <param name="token">Link token của yêu cầu.</param>
    /// <param name="now">Thời điểm kiểm.</param>
    /// <returns>Provider vừa liên kết (kèm <see cref="ExternalLoginLinked"/>); lỗi <see cref="IdentityErrors.InvalidSocialLink"/> khi token
    /// sai, hết hạn, thuộc tài khoản khác, hoặc email tài khoản chưa xác minh.</returns>
    /// <remarks>Người gọi phải kiểm phiên của chính tài khoản này và vừa xác thực (<see cref="IdentityErrors.ReauthenticationRequired"/>).
    /// Mật khẩu của tài khoản chưa xác minh email không chứng minh sở hữu email (có thể do người khác đăng ký trước): phải dùng mã email.</remarks>
    public Result<string> ConfirmExternalLink(string token, DateTimeOffset now) =>
        EmailVerifiedAt is not null && ExternalLinkRequest is { } pending && pending.Matches(token, now) ? Link(pending) : IdentityErrors.InvalidSocialLink;

    /// <summary>Gỡ danh tính provider đã liên kết.</summary>
    /// <param name="provider">Mã provider.</param>
    /// <returns>Thành công kèm <see cref="ExternalLoginUnlinked"/>; lỗi <see cref="IdentityErrors.ExternalLoginNotFound"/> khi chưa liên kết,
    /// <see cref="IdentityErrors.LastLoginMethod"/> khi đó là cách đăng nhập cuối cùng (không mật khẩu, không danh tính khác).</returns>
    /// <remarks>Xác thực lại do người gọi kiểm trước.</remarks>
    public Result UnlinkExternal(string provider)
    {
        var login = _externalLogins.FirstOrDefault(l => l.Provider == provider);
        if (login is null)
            return IdentityErrors.ExternalLoginNotFound;
        if (PasswordHash is null && _externalLogins.Count == 1)
            return IdentityErrors.LastLoginMethod;
        _externalLogins.Remove(login);
        Raise(new ExternalLoginUnlinked(Id, provider));
        return Result.Success();
    }

    Result<string> Link(ExternalLinkRequest pending)
    {
        var provider = pending.Provider;
        if (!_externalLogins.Any(l => l.Provider == provider && l.Subject == pending.Subject))
            _externalLogins.Add(new ExternalLogin(provider, pending.Subject));
        ExternalLinkRequest = null;
        Raise(new ExternalLoginLinked(Id, provider));
        return provider;
    }

    /// <summary>Chuẩn hoá định danh đăng nhập như lúc lưu: bỏ khoảng trắng hai đầu, chữ thường.</summary>
    /// <param name="identifier">Email hoặc username người dùng nhập.</param>
    /// <returns>Định danh đã chuẩn hoá; rỗng nếu không có.</returns>
    public static string NormalizeLogin(string? identifier) => (identifier ?? "").Trim().ToLowerInvariant();

    /// <summary>Kiểm định danh đã chuẩn hoá có dạng số điện thoại (chữ số, có thể có +, khoảng trắng, chấm, gạch).</summary>
    /// <param name="login">Định danh từ <see cref="NormalizeLogin"/>.</param>
    /// <returns><c>true</c> nếu là số điện thoại; username dạng này bị từ chối khi đăng ký để không lẫn với đăng nhập bằng số điện thoại.</returns>
    public static bool IsPhoneLike(string login) => PhonePattern().IsMatch(login);

    /// <summary>Thay bản băm mật khẩu bằng bản băm tham số mới (băm lại khi đăng nhập đúng).</summary>
    /// <param name="passwordHash">Bản băm mới của cùng mật khẩu.</param>
    public void Rehash(string passwordHash) => PasswordHash = passwordHash;

    /// <summary>Đổi locale và múi giờ hiển thị.</summary>
    /// <param name="locale">Locale BCP 47 (phần ngôn ngữ không phân biệt hoa thường); rỗng = bỏ chọn.</param>
    /// <param name="timeZone">Mã múi giờ IANA có thật, ví dụ <c>Europe/Berlin</c> (không nhận mã Windows hay <c>GMT+7</c>).</param>
    /// <returns>Thành công (kèm <see cref="AccountPreferencesChanged"/> khi có thay đổi); lỗi <see cref="IdentityErrors.InvalidLocale"/>
    /// hoặc <see cref="IdentityErrors.InvalidTimeZone"/>.</returns>
    /// <remarks>Không kiểm locale có đang bật ở localization: BFF chỉ áp locale đang bật, locale tắt thì rơi về mặc định.</remarks>
    public Result ChangePreferences(string? locale, string? timeZone)
    {
        locale = string.IsNullOrWhiteSpace(locale) ? null : NormalizeLocale(locale.Trim());
        if (locale is not null && !LocalePattern().IsMatch(locale))
            return IdentityErrors.InvalidLocale;
        if (string.IsNullOrEmpty(timeZone) || timeZone.Length > 64
            || !TimeZoneInfo.TryFindSystemTimeZoneById(timeZone, out var zone) || !zone.HasIanaId || zone.Id != timeZone)
            return IdentityErrors.InvalidTimeZone;
        if (locale == Locale && timeZone == TimeZone)
            return Result.Success();
        Locale = locale;
        TimeZone = timeZone;
        Raise(new AccountPreferencesChanged(Id, locale, timeZone));
        return Result.Success();
    }

    /// <summary>Cấp mã 6 chữ số + token link xác minh email mới, thay cặp cũ (gửi lại); hết hạn sau <see cref="EmailVerification.Lifetime"/>.</summary>
    /// <param name="now">Thời điểm cấp.</param>
    /// <returns>Mã và token thô để gửi email; lỗi <see cref="IdentityErrors.EmailVerificationUnavailable"/> khi tài khoản không có email
    /// hoặc đã xác minh.</returns>
    public Result<EmailVerificationSecret> IssueEmailVerification(DateTimeOffset now)
    {
        if (Email is null || EmailVerifiedAt is not null)
            return IdentityErrors.EmailVerificationUnavailable;
        var code = RandomNumberGenerator.GetInt32(0, 1_000_000).ToString("D6", System.Globalization.CultureInfo.InvariantCulture);
        var token = NewToken();
        var expiresAt = now + Accounts.EmailVerification.Lifetime;
        var (codeHash, tokenHash) = (Accounts.EmailVerification.HashCode(Id, code), Accounts.EmailVerification.HashToken(token));
        if (EmailVerification is null)
            EmailVerification = new EmailVerification(codeHash, tokenHash, expiresAt);
        else
            EmailVerification.Reset(codeHash, tokenHash, expiresAt);
        return new EmailVerificationSecret(code, token, expiresAt);
    }

    /// <summary>Xác minh email bằng mã 6 chữ số hoặc token của link đang chờ.</summary>
    /// <param name="code">Mã người dùng nhập; bỏ qua khi có <paramref name="token"/>.</param>
    /// <param name="token">Token trong link.</param>
    /// <param name="now">Thời điểm kiểm.</param>
    /// <returns>Thành công (đặt <see cref="EmailVerifiedAt"/>, xoá mã, kèm <see cref="EmailVerified"/>), hoặc thành công không đổi gì khi đã
    /// xác minh từ trước; lỗi <see cref="IdentityErrors.InvalidEmailVerification"/> khi sai, hết hạn hoặc không có mã chờ.</returns>
    /// <remarks>Sai thì tăng bộ đếm, tới <see cref="EmailVerification.MaxFailedAttempts"/> thì huỷ mã: người gọi phải commit dù trả lỗi.</remarks>
    public Result VerifyEmail(string? code, string? token, DateTimeOffset now)
    {
        if (EmailVerifiedAt is not null)
            return Result.Success();
        if (EmailVerification is not { } pending || pending.ExpiresAt <= now)
            return IdentityErrors.InvalidEmailVerification;
        var match = token is { Length: > 0 }
            ? CryptographicOperations.FixedTimeEquals(Accounts.EmailVerification.HashToken(token), pending.TokenHash)
            : code is { Length: > 0 } && CryptographicOperations.FixedTimeEquals(Accounts.EmailVerification.HashCode(Id, code), pending.CodeHash);
        if (!match)
        {
            pending.Fail();
            if (pending.FailedAttempts >= Accounts.EmailVerification.MaxFailedAttempts)
                EmailVerification = null;
            return IdentityErrors.InvalidEmailVerification;
        }
        EmailVerifiedAt = now;
        EmailVerification = null;
        Raise(new EmailVerified(Id));
        return Result.Success();
    }

    /// <summary>Cấp link đặt lại mật khẩu mới, thay link cũ; hết hạn sau <see cref="Accounts.PasswordReset.Lifetime"/>.</summary>
    /// <param name="now">Thời điểm cấp.</param>
    /// <returns>Token thô để gửi email; <c>null</c> khi tài khoản không có email.</returns>
    public PasswordResetSecret? IssuePasswordReset(DateTimeOffset now)
    {
        if (Email is null)
            return null;
        var token = NewToken();
        var expiresAt = now + Accounts.PasswordReset.Lifetime;
        if (PasswordReset is null)
            PasswordReset = new PasswordReset(Accounts.PasswordReset.HashToken(token), expiresAt);
        else
            PasswordReset.Reset(Accounts.PasswordReset.HashToken(token), expiresAt);
        return new PasswordResetSecret(token, expiresAt);
    }

    /// <summary>Đặt mật khẩu mới bằng token của link đặt lại đang chờ (dùng một lần).</summary>
    /// <param name="token">Token trong link.</param>
    /// <param name="passwordHash">Bản băm mật khẩu mới (đã qua <see cref="PasswordPolicy"/>).</param>
    /// <param name="now">Thời điểm đặt lại.</param>
    /// <returns>Thành công (thay mật khẩu, xoá link, kèm <see cref="PasswordResetCompleted"/>); lỗi
    /// <see cref="IdentityErrors.InvalidPasswordReset"/> khi sai, hết hạn hoặc không có link chờ.</returns>
    /// <remarks>Link tới được email chứng minh sở hữu email: tài khoản chưa xác minh thành đã xác minh (chặn chiếm trước tài khoản —
    /// mật khẩu do người đăng ký trước đặt bị thay). Người gọi phải thu hồi mọi refresh token của tài khoản.</remarks>
    public Result ResetPassword(string token, string passwordHash, DateTimeOffset now)
    {
        if (PasswordReset is not { } pending || pending.ExpiresAt <= now
            || !CryptographicOperations.FixedTimeEquals(Accounts.PasswordReset.HashToken(token), pending.TokenHash))
            return IdentityErrors.InvalidPasswordReset;
        PasswordHash = passwordHash;
        PasswordReset = null;
        if (EmailVerifiedAt is null)
        {
            EmailVerifiedAt = now;
            EmailVerification = null;
            Raise(new EmailVerified(Id));
        }
        Raise(new PasswordResetCompleted(Id));
        return Result.Success();
    }

    /// <summary>Ghi nhận một lần đăng nhập sai mật khẩu (audit, spec BRD).</summary>
    public void RecordLoginFailure() => Raise(new LoginFailed(Id));

    /// <summary>Ghi nhận phiên đăng nhập bị thu hồi (audit).</summary>
    /// <param name="familyId">Phiên (family refresh token).</param>
    /// <param name="reason"><c>logout</c>, <c>reuse</c> (token đã xoay bị đưa lại) hoặc <c>mfa</c> (thay bằng phiên có MFA).</param>
    public void RecordSessionRevoked(Guid familyId, string reason) => Raise(new SessionRevoked(Id, familyId, reason));

    /// <summary>Bắt đầu (hoặc làm lại) đăng ký MFA với secret mới đã mã hoá.</summary>
    /// <param name="secretEnc">Secret TOTP đã mã hoá.</param>
    /// <returns>Thành công; lỗi <see cref="IdentityErrors.MfaAlreadyEnrolled"/> nếu MFA đã bật.</returns>
    public Result BeginMfaEnrollment(byte[] secretEnc)
    {
        if (HasMfa)
            return IdentityErrors.MfaAlreadyEnrolled;
        if (Mfa is null)
            Mfa = new MfaTotp(secretEnc);
        else
            Mfa.Restart(secretEnc);
        return Result.Success();
    }

    /// <summary>Bật MFA khi mã khớp secret đang chờ; cấp bộ mã khôi phục mới (thay bộ cũ).</summary>
    /// <param name="secret">Secret đang chờ đã giải mã.</param>
    /// <param name="code">Mã 6 chữ số người dùng nhập.</param>
    /// <param name="now">Thời điểm kiểm.</param>
    /// <returns><see cref="MfaPolicy.RecoveryCodeCount"/> mã khôi phục (chỉ lộ một lần); lỗi <see cref="IdentityErrors.MfaNotEnrolled"/>
    /// nếu chưa bắt đầu đăng ký, <see cref="IdentityErrors.InvalidMfaCode"/> nếu sai mã.</returns>
    public Result<IReadOnlyList<string>> ConfirmMfa(byte[] secret, string? code, DateTimeOffset now)
    {
        if (Mfa is not { ConfirmedAt: null } pending)
            return IdentityErrors.MfaNotEnrolled;
        if (Totp.Match(secret, code ?? "", now, null) is not { } step)
            return IdentityErrors.InvalidMfaCode;
        pending.Confirm(now, step);
        string[] codes = [.. Enumerable.Range(0, MfaPolicy.RecoveryCodeCount).Select(_ => MfaPolicy.NewRecoveryCode())];
        _recoveryCodes.Clear();
        _recoveryCodes.AddRange(codes.Select(c => new RecoveryCode(MfaPolicy.HashRecoveryCode(MfaPolicy.NormalizeRecoveryCode(c)!))));
        Raise(new MfaEnabled(Id));
        return codes;
    }

    /// <summary>Tắt MFA: xoá secret TOTP và mọi mã khôi phục (bật lại phải đăng ký từ đầu).</summary>
    /// <returns>Thành công kèm <see cref="MfaDisabled"/>; lỗi <see cref="IdentityErrors.MfaRequiredForStaff"/> với nhân viên (MFA bắt buộc),
    /// <see cref="IdentityErrors.MfaNotEnrolled"/> khi chưa bật.</returns>
    /// <remarks>Xác thực lại (MFA trong 5 phút) do endpoint <c>[Sensitive]</c> kiểm trước khi gọi.</remarks>
    public Result DisableMfa()
    {
        if (Kind == AccountKind.Staff)
            return IdentityErrors.MfaRequiredForStaff;
        if (!HasMfa)
            return IdentityErrors.MfaNotEnrolled;
        Mfa = null;
        _recoveryCodes.Clear();
        Raise(new MfaDisabled(Id));
        return Result.Success();
    }

    /// <summary>Kiểm mã TOTP (chống phát lại bước đã dùng) hoặc mã khôi phục (mỗi mã dùng một lần).</summary>
    /// <param name="secret">Secret đã giải mã.</param>
    /// <param name="code">Mã 6 chữ số, hoặc mã khôi phục (không phân biệt hoa thường, bỏ gạch nối).</param>
    /// <param name="now">Thời điểm kiểm.</param>
    /// <returns>Thành công; lỗi <see cref="IdentityErrors.MfaNotEnrolled"/> hoặc <see cref="IdentityErrors.InvalidMfaCode"/>.</returns>
    public Result VerifyMfa(byte[] secret, string? code, DateTimeOffset now)
    {
        if (Mfa is not { ConfirmedAt: not null } mfa)
            return IdentityErrors.MfaNotEnrolled;
        var input = (code ?? "").Trim();
        if (input.Length == 6)
        {
            if (Totp.Match(secret, input, now, mfa.LastUsedStep) is not { } step)
                return IdentityErrors.InvalidMfaCode;
            mfa.Use(step);
            return Result.Success();
        }
        var hash = MfaPolicy.NormalizeRecoveryCode(input) is { } normalized ? MfaPolicy.HashRecoveryCode(normalized) : null;
        var match = hash is null ? null : _recoveryCodes.FirstOrDefault(c => c.UsedAt is null && c.CodeHash.AsSpan().SequenceEqual(hash));
        if (match is null)
            return IdentityErrors.InvalidMfaCode;
        match.Use(now);
        return Result.Success();
    }

    /// <summary>Gán vai trò trong phạm vi; ghi ảnh chụp phân công trước/sau vào sự kiện (audit).</summary>
    /// <param name="role">Vai trò.</param>
    /// <param name="scope">Phạm vi đã kiểm dạng (<see cref="Services.AssignmentPolicy.IsValidScope"/>).</param>
    /// <param name="actor">Người thực hiện.</param>
    /// <param name="roleCodes">Id → mã của mọi vai trò, để ảnh chụp dùng mã vai trò.</param>
    /// <returns><c>true</c> nếu đã gán, <c>false</c> nếu đã có (không đổi gì, không audit); lỗi <see cref="IdentityErrors.AssignmentKindMismatch"/>.</returns>
    public Result<bool> Grant(Role role, string scope, Guid actor, IReadOnlyDictionary<Guid, string> roleCodes)
    {
        if (role.Kind != Kind)
            return IdentityErrors.AssignmentKindMismatch;
        if (_assignments.Any(a => a.RoleId == role.Id && a.Scope == scope))
            return false;
        var before = Snapshot(roleCodes);
        _assignments.Add(new RoleAssignment(role.Id, scope, actor));
        Raise(new RoleAssignmentGranted(role.Code, scope, before, Snapshot(roleCodes)));
        return true;
    }

    /// <summary>Thu hồi một phân công; ghi ảnh chụp trước/sau vào sự kiện (audit).</summary>
    /// <param name="role">Vai trò.</param>
    /// <param name="scope">Phạm vi của phân công.</param>
    /// <param name="roleCodes">Id → mã của mọi vai trò.</param>
    /// <returns>Thành công; lỗi <see cref="IdentityErrors.AssignmentNotFound"/> khi không có phân công đó.</returns>
    public Result Revoke(Role role, string scope, IReadOnlyDictionary<Guid, string> roleCodes)
    {
        var assignment = _assignments.FirstOrDefault(a => a.RoleId == role.Id && a.Scope == scope);
        if (assignment is null)
            return IdentityErrors.AssignmentNotFound;
        var before = Snapshot(roleCodes);
        _assignments.Remove(assignment);
        Raise(new RoleAssignmentRevoked(role.Code, scope, before, Snapshot(roleCodes)));
        return Result.Success();
    }

    /// <summary>Mô tả an toàn để log: không chứa bản băm mật khẩu.</summary>
    /// <returns>Loại và Id tài khoản.</returns>
    public override string ToString() => $"Account {Kind} {Id}";

    // Thứ tự ordinal (như COLLATE "C") để ảnh chụp trước/sau ổn định.
    List<AssignmentItem> Snapshot(IReadOnlyDictionary<Guid, string> roleCodes) =>
    [
        .. _assignments.Select(a => new AssignmentItem(roleCodes.GetValueOrDefault(a.RoleId, a.RoleId.ToString()), a.Scope))
            .OrderBy(i => i.Role, StringComparer.Ordinal).ThenBy(i => i.Scope, StringComparer.Ordinal),
    ];

    static string NewToken() => Convert.ToBase64String(RandomNumberGenerator.GetBytes(32)).TrimEnd('=').Replace('+', '-').Replace('/', '_');

    static string? Normalize(string? value) => string.IsNullOrWhiteSpace(value) ? null : value.Trim().ToLowerInvariant();

    // Phần ngôn ngữ chữ thường (EN → en), phần sau giữ nguyên (zh-Hant).
    static string NormalizeLocale(string locale) => locale.IndexOf('-') is var i and > 0
        ? locale[..i].ToLowerInvariant() + locale[i..]
        : locale.ToLowerInvariant();

    [GeneratedRegex("^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$")]
    private static partial Regex LocalePattern();

    [GeneratedRegex(@"^\+?[0-9][0-9 .-]{7,19}$")]
    private static partial Regex PhonePattern();

    [GeneratedRegex("^[a-z0-9._-]{3,50}$")]
    private static partial Regex UsernamePattern();
}
