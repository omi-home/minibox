using System.Net;
using System.Net.Http.Headers;
using System.Net.Http.Json;
using Microsoft.AspNetCore.Mvc.Testing;
using Minibox.Identity.Api.Endpoints.Auth;
using Minibox.Identity.Application.Features.Mfa.Commands.BeginMfaEnrollment;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Infrastructure.Security;

namespace Minibox.Identity.IntegrationTests;

/// <summary>Khách tự bật/tắt MFA TOTP qua API thật (spec §3.5); tắt là thao tác nhạy cảm cần xác thực lại.</summary>
public sealed class CustomerMfaTests : IAsyncLifetime
{
    const string Password = "Mat-khau-du-dai-1";
    IdentityHost _host = null!;
    WebApplicationFactory<Program> _api = null!;

    static CancellationToken Ct => TestContext.Current.CancellationToken;

    public async ValueTask InitializeAsync()
    {
        _host = await IdentityHost.StartAsync();
        var hash = new Argon2idPasswordHasher().Hash(Password);
        await _host.Exec($"INSERT INTO account (id, kind, email, password_hash) VALUES ('{Guid.CreateVersion7()}', 'customer', 'khach@minibox.vn', '{hash}'), ('{Guid.CreateVersion7()}', 'staff', 'an@minibox.vn', '{hash}')");
        _api = _host.CreateApi();
    }

    public ValueTask DisposeAsync() => _host.DisposeAsync();

    async Task<HttpResponseMessage> Post(string path, object? body, string? bearer = null)
    {
        var client = _api.CreateClient();
        client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString());
        if (bearer is not null)
            client.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", bearer);
        return await client.PostAsJsonAsync(path, body ?? new { }, Ct);
    }

    static async Task<T> Ok<T>(HttpResponseMessage response)
    {
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        return (await response.Content.ReadFromJsonAsync<T>(Ct))!;
    }

    Task<TokenResponse> Login(string email) => Post("/auth/login", new LoginRequest(email, Password, "10.0.0.1")).ContinueWith(t => Ok<TokenResponse>(t.Result)).Unwrap();

    async Task<string> EnrollRecoveryCode(string accessToken)
    {
        var enrollment = await Ok<MfaEnrollment>(await Post("/auth/mfa/enrollment", null, accessToken));
        var code = Totp.Code(MfaTests.Base32Decode(enrollment.Secret), Totp.StepAt(DateTimeOffset.UtcNow));
        return (await Ok<string[]>(await Post("/auth/mfa/enrollment/confirm", new MfaConfirmRequest(code), accessToken)))[0];
    }

    [Fact(DisplayName = "ac247_4 Khách bật MFA (đăng nhập sau đó đòi MFA), tắt cần xác thực lại: phiên chỉ mật khẩu 401 step_up_required, phiên MFA mới tắt được")]
    public async Task ac247_4_customer_enables_and_disables_mfa()
    {
        var first = await Login("khach@minibox.vn");
        Assert.False(first.MfaRequired);
        var recovery = await EnrollRecoveryCode(first.AccessToken);

        var pwdOnly = await Login("khach@minibox.vn");
        Assert.Equal(["pwd"], pwdOnly.AuthMethods);
        Assert.True(pwdOnly.MfaRequired);
        var stepUp = await Post("/auth/mfa/disable", null, pwdOnly.AccessToken);
        Assert.Equal(HttpStatusCode.Unauthorized, stepUp.StatusCode);
        Assert.Contains("step_up_required", await stepUp.Content.ReadAsStringAsync(Ct));

        var mfa = await Ok<TokenResponse>(await Post("/auth/mfa/verify", new MfaVerifyRequest(recovery, pwdOnly.RefreshToken), pwdOnly.AccessToken));
        Assert.False(mfa.MfaRequired);
        Assert.Equal(HttpStatusCode.NoContent, (await Post("/auth/mfa/disable", null, mfa.AccessToken)).StatusCode);

        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM mfa_totp"));
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM mfa_recovery_code"));
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM audit_log WHERE action = 'MfaDisabled'"));
        Assert.False((await Login("khach@minibox.vn")).MfaRequired);
        var again = await Post("/auth/mfa/disable", null, mfa.AccessToken);
        Assert.Contains("Identity.MfaNotEnrolled", await again.Content.ReadAsStringAsync(Ct));
    }

    [Fact(DisplayName = "Nhân viên không tự tắt được MFA (bắt buộc); đăng nhập chỉ mật khẩu của nhân viên luôn MfaRequired")]
    public async Task staff_cannot_disable_mfa()
    {
        var pwdOnly = await Login("an@minibox.vn");
        Assert.True(pwdOnly.MfaRequired);
        var recovery = await EnrollRecoveryCode(pwdOnly.AccessToken);
        var mfa = await Ok<TokenResponse>(await Post("/auth/mfa/verify", new MfaVerifyRequest(recovery, pwdOnly.RefreshToken), pwdOnly.AccessToken));

        var response = await Post("/auth/mfa/disable", null, mfa.AccessToken);
        Assert.Equal(HttpStatusCode.Forbidden, response.StatusCode);
        Assert.Contains("Identity.MfaRequiredForStaff", await response.Content.ReadAsStringAsync(Ct));
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM mfa_totp WHERE confirmed_at IS NOT NULL"));
    }

    [Fact(DisplayName = "Refresh token khách 30 ngày trượt: mỗi lần làm mới gia hạn thêm 30 ngày, không có hạn tuyệt đối")]
    public async Task customer_refresh_token_slides_30_days()
    {
        var login = await Login("khach@minibox.vn");
        Assert.InRange(login.RefreshTokenExpiresAt - DateTimeOffset.UtcNow, TimeSpan.FromDays(30) - TimeSpan.FromMinutes(1), TimeSpan.FromDays(30));
        var refreshed = await Ok<TokenResponse>(await Post("/auth/refresh", new RefreshRequest(login.RefreshToken)));
        Assert.True(refreshed.RefreshTokenExpiresAt >= login.RefreshTokenExpiresAt);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(family_expires_at) FROM refresh_token"));
    }
}
