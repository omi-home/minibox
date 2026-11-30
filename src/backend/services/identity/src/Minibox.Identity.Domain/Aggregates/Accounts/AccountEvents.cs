using System.Text.Json.Serialization;
using Minibox.BuildingBlocks.Domain;

namespace Minibox.Identity.Domain.Aggregates.Accounts;

/// <summary>Tài khoản vừa được tạo; Unit of Work ghi <c>audit_log</c> và phát <c>identity.AccountRegistered.v1</c> qua outbox.</summary>
/// <param name="AccountId">Id tài khoản.</param>
/// <param name="Kind">Loại tài khoản.</param>
/// <remarks>Không mang email/username: payload vào audit_log và message liên service không chứa PII.</remarks>
public sealed record AccountRegistered(Guid AccountId, AccountKind Kind) : IDomainEvent;

/// <summary>Email của tài khoản vừa được xác minh (audit).</summary>
/// <param name="AccountId">Id tài khoản.</param>
public sealed record EmailVerified(Guid AccountId) : IDomainEvent;

/// <summary>Mật khẩu vừa được đặt lại qua link email; mọi phiên của tài khoản bị thu hồi (audit).</summary>
/// <param name="AccountId">Id tài khoản.</param>
public sealed record PasswordResetCompleted(Guid AccountId) : IDomainEvent;

/// <summary>Đăng nhập sai mật khẩu vào tài khoản có thật (chỉ audit, không phát ra ngoài).</summary>
/// <param name="AccountId">Id tài khoản.</param>
public sealed record LoginFailed(Guid AccountId) : IDomainEvent;

/// <summary>MFA vừa được bật (audit).</summary>
/// <param name="AccountId">Id tài khoản.</param>
public sealed record MfaEnabled(Guid AccountId) : IDomainEvent;

/// <summary>Khách vừa tắt MFA (audit).</summary>
/// <param name="AccountId">Id tài khoản.</param>
public sealed record MfaDisabled(Guid AccountId) : IDomainEvent;

/// <summary>Một phiên đăng nhập bị thu hồi (audit).</summary>
/// <param name="AccountId">Id tài khoản.</param>
/// <param name="FamilyId">Phiên (family refresh token).</param>
/// <param name="Reason"><c>logout</c>, <c>reuse</c> hoặc <c>mfa</c>.</param>
public sealed record SessionRevoked(Guid AccountId, Guid FamilyId, string Reason) : IDomainEvent;

/// <summary>Tài khoản đổi tùy chọn hiển thị (audit).</summary>
/// <param name="AccountId">Id tài khoản.</param>
/// <param name="Locale">Locale mới; <c>null</c> = bỏ chọn.</param>
/// <param name="TimeZone">Múi giờ IANA mới.</param>
public sealed record AccountPreferencesChanged(Guid AccountId, string? Locale, string TimeZone) : IDomainEvent;

/// <summary>Một dòng của ảnh chụp phân công.</summary>
/// <param name="Role">Mã vai trò.</param>
/// <param name="Scope">Phạm vi.</param>
public sealed record AssignmentItem([property: JsonPropertyName("role")] string Role, [property: JsonPropertyName("scope")] string Scope);

/// <summary>Vai trò vừa được gán (audit: phân công trước/sau, spec §3.6).</summary>
/// <param name="Role">Mã vai trò.</param>
/// <param name="Scope">Phạm vi.</param>
/// <param name="Before">Phân công trước thay đổi.</param>
/// <param name="After">Phân công sau thay đổi.</param>
public sealed record RoleAssignmentGranted(
    [property: JsonPropertyName("role")] string Role,
    [property: JsonPropertyName("scope")] string Scope,
    [property: JsonPropertyName("before")] IReadOnlyList<AssignmentItem> Before,
    [property: JsonPropertyName("after")] IReadOnlyList<AssignmentItem> After) : IDomainEvent;

/// <summary>Phân công vừa bị thu hồi (audit: phân công trước/sau, spec §3.6).</summary>
/// <param name="Role">Mã vai trò.</param>
/// <param name="Scope">Phạm vi.</param>
/// <param name="Before">Phân công trước thay đổi.</param>
/// <param name="After">Phân công sau thay đổi.</param>
public sealed record RoleAssignmentRevoked(
    [property: JsonPropertyName("role")] string Role,
    [property: JsonPropertyName("scope")] string Scope,
    [property: JsonPropertyName("before")] IReadOnlyList<AssignmentItem> Before,
    [property: JsonPropertyName("after")] IReadOnlyList<AssignmentItem> After) : IDomainEvent;

/// <summary>Danh tính Google/Facebook vừa được liên kết sau xác minh (audit, spec §3.3).</summary>
/// <param name="AccountId">Id tài khoản.</param>
/// <param name="Provider">Mã provider.</param>
/// <remarks>Không mang subject phía provider (định danh cá nhân).</remarks>
public sealed record ExternalLoginLinked(Guid AccountId, string Provider) : IDomainEvent;

/// <summary>Danh tính Google/Facebook vừa bị gỡ liên kết (audit).</summary>
/// <param name="AccountId">Id tài khoản.</param>
/// <param name="Provider">Mã provider.</param>
public sealed record ExternalLoginUnlinked(Guid AccountId, string Provider) : IDomainEvent;
