using System.Net;
using System.Net.Http.Json;
using System.Text.RegularExpressions;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.DependencyInjection;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Features.Accounts.Commands.RegisterCustomer;
using Minibox.Identity.Application.Features.Accounts.Commands.ResendEmailVerification;
using Minibox.Identity.Application.Features.Accounts.Commands.VerifyEmail;
using Minibox.Identity.Domain.Aggregates.Accounts;
using Minibox.Identity.Domain.Errors;
using Minibox.Identity.Infrastructure;
using Minibox.Identity.Infrastructure.Integrations.Email;

namespace Minibox.Identity.IntegrationTests;

/// <summary>Xác minh email bằng mã/link 10 phút và gửi lại có giới hạn (spec §3.4, CFG-21) qua Api thật + PostgreSQL tạm.</summary>
public sealed class EmailVerificationTests : IAsyncLifetime
{
    const string Password = "tra-sua-tran-chau-42";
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
        Assert.True((await IdentityHost.Send<Result>(_api, new RegisterCustomer(email, null, Password, ip))).IsSuccess);

    Task<Result> Verify(string? email, string? code, string? token = null) => IdentityHost.Send<Result>(_api, new VerifyEmail(email, code, token));

    Task<Result> Resend(string email, string ip = "10.0.0.1") => IdentityHost.Send<Result>(_api, new ResendEmailVerification(email, ip));

    List<string> MailsTo(string email) => [.. _api.Services.GetRequiredService<FakeEmailSender>().Sent.Where(m => m.To == email).Select(m => m.Body)];

    (string Code, string Token) LastSecret(string email)
    {
        var body = MailsTo(email)[^1];
        return (Regex.Match(body, @"của bạn: (\d{6})").Groups[1].Value, Regex.Match(body, @"\?token=([A-Za-z0-9_-]+)").Groups[1].Value);
    }

    Task<bool> IsVerified(string email) =>
        _host.Scalar<bool>($"SELECT email_verified_at IS NOT NULL FROM account WHERE email = '{email}'");

    [Fact(DisplayName = "ac247_2 Mã và link xác minh còn dùng được tới trước 10 phút, đúng 10 phút thì hết hạn")]
    public async Task ac247_2_code_and_link_expire_after_10_minutes()
    {
        await Register("ma-kip@minibox.vn");
        await Register("link-kip@minibox.vn", "10.0.0.2");
        await Register("ma-tre@minibox.vn", "10.0.0.3");
        await Register("link-tre@minibox.vn", "10.0.0.4");

        _time.Now += TimeSpan.FromMinutes(10) - TimeSpan.FromSeconds(1);
        Assert.True((await Verify("ma-kip@minibox.vn", LastSecret("ma-kip@minibox.vn").Code)).IsSuccess);
        Assert.True((await Verify(null, null, LastSecret("link-kip@minibox.vn").Token)).IsSuccess);

        _time.Now += TimeSpan.FromSeconds(1);
        Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify("ma-tre@minibox.vn", LastSecret("ma-tre@minibox.vn").Code)).Error.Code);
        Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify(null, null, LastSecret("link-tre@minibox.vn").Token)).Error.Code);

        Assert.True(await IsVerified("ma-kip@minibox.vn") && await IsVerified("link-kip@minibox.vn"));
        Assert.False(await IsVerified("ma-tre@minibox.vn") || await IsVerified("link-tre@minibox.vn"));
    }

    [Fact(DisplayName = "Xác minh bằng link qua API: 204, đặt email_verified_at, xoá mã chờ, ghi audit EmailVerified; link dùng lại thì không còn hiệu lực")]
    public async Task verify_by_link_via_api()
    {
        await Register("lan@minibox.vn");
        var token = LastSecret("lan@minibox.vn").Token;
        var client = _api.CreateClient();
        client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString());
        Assert.Equal(HttpStatusCode.NoContent, (await client.PostAsJsonAsync("/auth/email/verify", new { token }, Ct)).StatusCode);

        Assert.True(await IsVerified("lan@minibox.vn"));
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM email_verification"));
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM audit_log WHERE action = 'EmailVerified'"));
        Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify(null, null, token)).Error.Code);
        Assert.True((await Verify("lan@minibox.vn", "000000")).IsSuccess);           // đã xác minh: thành công, không đổi gì
    }

    [Fact(DisplayName = "Nhập sai mã 5 lần thì mã bị huỷ (mã đúng cũng không còn dùng được); mã của email này không xác minh được email khác")]
    public async Task wrong_code_attempts_invalidate_code()
    {
        await Register("lan@minibox.vn");
        await Register("khac@minibox.vn", "10.0.0.2");
        var code = LastSecret("lan@minibox.vn").Code;
        Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify("khac@minibox.vn", code == LastSecret("khac@minibox.vn").Code ? "x" : code)).Error.Code);
        Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify("khong-co@minibox.vn", code)).Error.Code);

        var wrong = code == "000000" ? "111111" : "000000";
        for (var i = 0; i < EmailVerification.MaxFailedAttempts - 1; i++)
            Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify("lan@minibox.vn", wrong)).Error.Code);
        Assert.Equal(4, await _host.Scalar<int>("SELECT failed_attempts FROM email_verification v JOIN account a ON a.id = v.account_id WHERE a.email = 'lan@minibox.vn'"));
        Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify("lan@minibox.vn", wrong)).Error.Code);
        Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify("lan@minibox.vn", code)).Error.Code);
        Assert.False(await IsVerified("lan@minibox.vn"));
    }

    [Fact(DisplayName = "Gửi lại cấp mã mới (mã cũ hết hiệu lực, hạn 10 phút tính lại); email không có tài khoản trả thành công, không gửi")]
    public async Task resend_replaces_code()
    {
        await Register("lan@minibox.vn");
        var old = LastSecret("lan@minibox.vn");
        _time.Now += TimeSpan.FromMinutes(8);
        Assert.True((await Resend("LAN@minibox.vn")).IsSuccess);
        Assert.Equal(2, MailsTo("lan@minibox.vn").Count);
        Assert.True((await Resend("khong-co@minibox.vn")).IsSuccess);
        Assert.Empty(MailsTo("khong-co@minibox.vn"));

        Assert.Equal(IdentityErrors.InvalidEmailVerification.Code, (await Verify(null, null, old.Token)).Error.Code);
        _time.Now += TimeSpan.FromMinutes(9);    // 17 phút sau đăng ký, 9 phút sau gửi lại
        Assert.True((await Verify("lan@minibox.vn", LastSecret("lan@minibox.vn").Code)).IsSuccess);
        Assert.True((await Resend("lan@minibox.vn")).IsSuccess);
        Assert.Equal(2, MailsTo("lan@minibox.vn").Count);    // đã xác minh: không gửi nữa
    }

    [Fact(DisplayName = "Gửi lại bị giới hạn theo email (cả khi đổi IP) và theo IP; hết khóa thì gửi lại được")]
    public async Task resend_rate_limited_per_email_and_ip()
    {
        await Register("lan@minibox.vn");
        for (var i = 0; i < ResendEmailVerificationHandler.EmailThreshold; i++)
            Assert.True((await Resend("lan@minibox.vn", $"10.1.0.{i}")).IsSuccess);
        Assert.Equal(IdentityErrors.EmailVerificationThrottled, (await Resend("lan@minibox.vn", "10.1.1.1")).Error);
        Assert.Equal(1 + ResendEmailVerificationHandler.EmailThreshold, MailsTo("lan@minibox.vn").Count);

        for (var i = 0; i < RegisterCustomerHandler.IpThreshold; i++)
            Assert.True((await Resend($"do-{i}@minibox.vn", "10.2.2.2")).IsSuccess);
        Assert.Equal(IdentityErrors.EmailVerificationThrottled, (await Resend("do-khac@minibox.vn", "10.2.2.2")).Error);

        _time.Now += TimeSpan.FromHours(2);
        Assert.True((await Resend("lan@minibox.vn", "10.1.1.1")).IsSuccess);
        Assert.Equal(2 + ResendEmailVerificationHandler.EmailThreshold, MailsTo("lan@minibox.vn").Count);
    }

    [Fact(DisplayName = "Cổng email: production từ chối fake; mặc định SMTP (Mailpit); provider lạ bị từ chối")]
    public void email_provider_selection()
    {
        static IConfiguration Config(string? provider) =>
            new ConfigurationBuilder().AddInMemoryCollection(provider is null ? [] : [new("Email:Provider", provider)]).Build();
        Assert.Throws<InvalidOperationException>(() => new ServiceCollection().AddIdentityEmail(Config("fake"), production: true));
        Assert.Throws<InvalidOperationException>(() => new ServiceCollection().AddIdentityEmail(Config("sendgrid"), production: false));
        var services = new ServiceCollection().AddIdentityEmail(Config(null), production: true).BuildServiceProvider();
        Assert.IsType<SmtpEmailSender>(services.GetRequiredService<Minibox.Identity.Application.Abstractions.IEmailSender>());
    }
}
