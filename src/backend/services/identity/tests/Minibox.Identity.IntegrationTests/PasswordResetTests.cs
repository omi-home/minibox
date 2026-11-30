using System.Net;
using System.Net.Http.Json;
using System.Text.RegularExpressions;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.Extensions.DependencyInjection;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Features.Accounts.Commands.RegisterCustomer;
using Minibox.Identity.Application.Features.Accounts.Commands.RequestPasswordReset;
using Minibox.Identity.Application.Features.Accounts.Commands.ResetPassword;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Application.Features.Sessions.Commands.Login;
using Minibox.Identity.Application.Features.Sessions.Commands.RefreshSession;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Errors;
using Minibox.Identity.Infrastructure.Integrations.Email;

namespace Minibox.Identity.IntegrationTests;

/// <summary>Quên mật khẩu: link đặt lại một lần, có hạn; đặt lại thu hồi mọi refresh token (spec §3.1, §3.2) qua Api thật + PostgreSQL tạm.</summary>
public sealed class PasswordResetTests : IAsyncLifetime
{
    const string OldPassword = "tra-sua-tran-chau-42";
    const string NewPassword = "banh-mi-pate-trung-7";
    readonly FakeTime _time = new(new DateTimeOffset(2026, 11, 30, 3, 0, 0, TimeSpan.Zero));
    IdentityHost _host = null!;
    WebApplicationFactory<Program> _api = null!;

    static CancellationToken Ct => TestContext.Current.CancellationToken;

    public async ValueTask InitializeAsync()
    {
        _host = await IdentityHost.StartAsync();
        _api = _host.CreateApi(s => s.AddSingleton<TimeProvider>(_time));
    }

    public ValueTask DisposeAsync() => _host.DisposeAsync();

    async Task Register(string email, string ip = "10.0.0.1") =>
        Assert.True((await IdentityHost.Send<Result>(_api, new RegisterCustomer(email, null, OldPassword, ip))).IsSuccess);

    Task<Result<TokenResponse>> Login(string email, string password) =>
        IdentityHost.Send<Result<TokenResponse>>(_api, new Login(email, password, "10.9.9.9"));

    Task<Result> Forgot(string email, string ip = "10.0.0.1") => IdentityHost.Send<Result>(_api, new RequestPasswordReset(email, ip));

    Task<Result> Reset(string token, string password = NewPassword) => IdentityHost.Send<Result>(_api, new ResetPassword(token, password));

    List<string> ResetMailsTo(string email) =>
        [.. _api.Services.GetRequiredService<FakeEmailSender>().Sent.Where(m => m.To == email && m.Subject.Contains("mật khẩu")).Select(m => m.Body)];

    string LastToken(string email) => Regex.Match(ResetMailsTo(email)[^1], @"\?token=([A-Za-z0-9_-]+)").Groups[1].Value;

    [Fact(DisplayName = "ac247_5 Quên mật khẩu đặt lại qua link email: mọi refresh token cũ bị thu hồi, mật khẩu mới đăng nhập được, mật khẩu cũ thì không")]
    public async Task ac247_5_reset_revokes_all_refresh_tokens()
    {
        await Register("lan@minibox.vn");
        var phone = (await Login("lan@minibox.vn", OldPassword)).Value;
        var laptop = (await Login("lan@minibox.vn", OldPassword)).Value;

        Assert.True((await Forgot("Lan@Minibox.vn")).IsSuccess);
        Assert.True((await Reset(LastToken("lan@minibox.vn"))).IsSuccess);

        foreach (var session in new[] { phone, laptop })
            Assert.Equal(IdentityErrors.InvalidRefreshToken.Code,
                (await IdentityHost.Send<Result<TokenResponse>>(_api, new RefreshSession(session.RefreshToken))).Error.Code);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM refresh_token WHERE revoked_at IS NULL"));
        Assert.Equal(IdentityErrors.InvalidCredentials.Code, (await Login("lan@minibox.vn", OldPassword)).Error.Code);
        Assert.True((await Login("lan@minibox.vn", NewPassword)).IsSuccess);
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM audit_log WHERE action = 'PasswordResetCompleted'"));
    }

    [Fact(DisplayName = "Link đặt lại chỉ dùng một lần, hết hạn sau 30 phút; yêu cầu mới thay link cũ")]
    public async Task token_single_use_and_expires()
    {
        await Register("lan@minibox.vn");
        Assert.True((await Forgot("lan@minibox.vn")).IsSuccess);
        var old = LastToken("lan@minibox.vn");
        Assert.True((await Forgot("lan@minibox.vn")).IsSuccess);
        var current = LastToken("lan@minibox.vn");
        Assert.Equal(IdentityErrors.InvalidPasswordReset.Code, (await Reset(old)).Error.Code);

        _time.Now += PasswordReset.Lifetime;
        Assert.Equal(IdentityErrors.InvalidPasswordReset.Code, (await Reset(current)).Error.Code);

        Assert.True((await Forgot("lan@minibox.vn")).IsSuccess);
        var fresh = LastToken("lan@minibox.vn");
        _time.Now += PasswordReset.Lifetime - TimeSpan.FromSeconds(1);
        Assert.True((await Reset(fresh)).IsSuccess);
        Assert.Equal(IdentityErrors.InvalidPasswordReset.Code, (await Reset(fresh, "mat-khau-khac-nua-99")).Error.Code);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM password_reset"));
        Assert.True((await Login("lan@minibox.vn", NewPassword)).IsSuccess);
    }

    [Fact(DisplayName = "Mật khẩu mới yếu bị từ chối và link vẫn còn dùng được; token rác/quá dài trả lỗi chung")]
    public async Task weak_password_keeps_token()
    {
        await Register("lan@minibox.vn");
        await Forgot("lan@minibox.vn");
        var token = LastToken("lan@minibox.vn");
        Assert.Equal(IdentityErrors.PasswordTooShort.Code, (await Reset(token, "ngan")).Error.Code);
        Assert.Equal(IdentityErrors.InvalidPasswordReset.Code, (await Reset("khong-phai-token")).Error.Code);
        Assert.False((await Reset(new string('a', 200))).IsSuccess);
        Assert.True((await Reset(token)).IsSuccess);
    }

    [Fact(DisplayName = "Email không có tài khoản: thành công, không gửi; giới hạn theo email (cả khi đổi IP) và theo IP")]
    public async Task forgot_hides_existence_and_is_rate_limited()
    {
        await Register("lan@minibox.vn");
        Assert.True((await Forgot("khong-co@minibox.vn")).IsSuccess);
        Assert.Empty(ResetMailsTo("khong-co@minibox.vn"));

        for (var i = 0; i < RequestPasswordResetHandler.EmailThreshold; i++)
            Assert.True((await Forgot("lan@minibox.vn", $"10.1.0.{i}")).IsSuccess);
        Assert.Equal(IdentityErrors.PasswordResetThrottled, (await Forgot("lan@minibox.vn", "10.1.1.1")).Error);
        Assert.Equal(RequestPasswordResetHandler.EmailThreshold, ResetMailsTo("lan@minibox.vn").Count);

        for (var i = 0; i < RegisterCustomerHandler.IpThreshold; i++)
            Assert.True((await Forgot($"do-{i}@minibox.vn", "10.2.2.2")).IsSuccess);
        Assert.Equal(IdentityErrors.PasswordResetThrottled, (await Forgot("do-khac@minibox.vn", "10.2.2.2")).Error);

        _time.Now += TimeSpan.FromHours(2);
        Assert.True((await Forgot("lan@minibox.vn", "10.1.1.1")).IsSuccess);
    }

    [Fact(DisplayName = "Đặt lại qua link chứng minh sở hữu email: tài khoản chưa xác minh thành đã xác minh (247.4); API trả 204")]
    public async Task reset_via_api_verifies_email()
    {
        await Register("lan@minibox.vn");
        var client = _api.CreateClient();
        client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString());
        Assert.Equal(HttpStatusCode.NoContent,
            (await client.PostAsJsonAsync("/auth/password/forgot", new { email = "lan@minibox.vn", ip = "10.0.0.5" }, Ct)).StatusCode);
        client.DefaultRequestHeaders.Remove("Idempotency-Key");
        client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString());
        Assert.Equal(HttpStatusCode.NoContent,
            (await client.PostAsJsonAsync("/auth/password/reset", new { token = LastToken("lan@minibox.vn"), password = NewPassword }, Ct)).StatusCode);

        Assert.True(await _host.Scalar<bool>("SELECT email_verified_at IS NOT NULL FROM account WHERE email = 'lan@minibox.vn'"));
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM email_verification"));
    }
}
