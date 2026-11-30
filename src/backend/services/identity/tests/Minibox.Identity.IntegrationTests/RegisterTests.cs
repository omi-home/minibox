using System.Net;
using System.Net.Http.Json;
using System.Text;
using System.Text.Json;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.Extensions.DependencyInjection;
using Minibox.BuildingBlocks.Domain;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Application.Features.Accounts.Commands.RegisterCustomer;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Application.Features.Sessions.Commands.Login;
using Minibox.Identity.Domain.Errors;
using Minibox.Identity.Infrastructure.Integrations.Email;
using Minibox.Identity.Infrastructure.Messaging;
using RabbitMQ.Client;

namespace Minibox.Identity.IntegrationTests;

/// <summary>Đăng ký tài khoản khách qua Api thật + PostgreSQL/RabbitMQ tạm (spec §3.1).</summary>
public sealed class RegisterTests : IAsyncLifetime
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

    Task<Result> Register(string? email, string? username, string password = Password, string ip = "10.0.0.1") =>
        IdentityHost.Send<Result>(_api, new RegisterCustomer(email, username, password, ip));

    [Fact(DisplayName = "ac247_1 Đăng ký qua API tạo tài khoản customer chưa xác minh (mật khẩu băm Argon2id, đăng nhập được bằng email hoặc username) và gửi mã + link xác minh tới email")]
    public async Task ac247_1_register_creates_unverified_customer_and_sends_code()
    {
        var client = _api.CreateClient();
        client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString());
        var response = await client.PostAsJsonAsync("/auth/register", new { email = " Lan@Minibox.VN ", username = "lan.nguyen", password = Password, ip = "10.0.0.1" }, Ct);
        Assert.Equal(HttpStatusCode.NoContent, response.StatusCode);
        Assert.Equal("", await response.Content.ReadAsStringAsync(Ct));    // không trả id: phản hồi như nhau dù tài khoản đã tồn tại

        Assert.Equal("customer|lan.nguyen|unverified|argon2id",
            await _host.Scalar<string>("SELECT kind || '|' || username || '|' || CASE WHEN email_verified_at IS NULL THEN 'unverified' ELSE 'verified' END"
                + " || '|' || split_part(password_hash, '$', 2) FROM account WHERE email = 'lan@minibox.vn'"));
        Assert.True((await IdentityHost.Send<Result<TokenResponse>>(_api, new Login("lan.nguyen", Password, "10.0.0.1"))).IsSuccess);
        Assert.True((await IdentityHost.Send<Result<TokenResponse>>(_api, new Login("LAN@minibox.vn", Password, "10.0.0.1"))).IsSuccess);

        var mail = Assert.Single(_api.Services.GetRequiredService<FakeEmailSender>().Sent);
        Assert.Equal("lan@minibox.vn", mail.To);
        Assert.Matches(@"Mã xác minh email của bạn: \d{6}", mail.Body);
        Assert.Contains("/xac-minh-email?token=", mail.Body);
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM email_verification v JOIN account a ON a.id = v.account_id"
            + " WHERE a.email = 'lan@minibox.vn' AND v.expires_at = '2026-11-30 03:10:00+00'"));
    }

    [Fact(DisplayName = "Đăng ký chỉ bằng username hoặc trùng tài khoản đã có không gửi email")]
    public async Task register_without_new_email_sends_nothing()
    {
        Assert.True((await Register(null, "chi.username")).IsSuccess);
        Assert.True((await Register("lan@minibox.vn", null)).IsSuccess);
        Assert.True((await Register("lan@minibox.vn", null, ip: "10.0.0.2")).IsSuccess);
        Assert.Equal(["lan@minibox.vn"], _api.Services.GetRequiredService<FakeEmailSender>().Sent.Select(m => m.To));
    }

    [Fact(DisplayName = "Mật khẩu ngắn/phổ biến, email/username sai dạng (kể cả username dạng số điện thoại) hoặc thiếu cả hai bị 400 và không ghi gì")]
    public async Task register_validates_input()
    {
        Assert.Equal(IdentityErrors.PasswordTooShort, (await Register("a@minibox.vn", null, "ngan-qua")).Error);
        Assert.Equal(IdentityErrors.PasswordTooCommon, (await Register("a@minibox.vn", null, "password123")).Error);
        Assert.Equal(IdentityErrors.InvalidEmail, (await Register("khong-phai-email", null)).Error);
        Assert.Equal(IdentityErrors.InvalidUsername, (await Register(null, "A B")).Error);
        Assert.Equal(IdentityErrors.LoginRequired, (await Register(null, null)).Error);
        Assert.Equal(IdentityErrors.InvalidUsername, (await Register(null, "12345678")).Error);       // dạng số điện thoại: không đăng nhập được khi cờ tắt
        Assert.Equal(IdentityErrors.InvalidUsername, (await Register(null, "0912.345.678")).Error);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM account"));
    }

    [Fact(DisplayName = "Đăng ký trùng email/username trả cùng kết quả thành công như tài khoản mới (không tiết lộ tồn tại), không tạo thêm, không đổi mật khẩu cũ")]
    public async Task register_does_not_reveal_existing_account()
    {
        Assert.True((await Register("lan@minibox.vn", "lan.nguyen")).IsSuccess);
        var hash = await _host.Scalar<string>("SELECT password_hash FROM account WHERE email = 'lan@minibox.vn'");

        Assert.True((await Register("LAN@minibox.vn", null, "mat-khau-khac-hoan-toan", "10.0.0.2")).IsSuccess);
        Assert.True((await Register("khac@minibox.vn", "lan.nguyen", "mat-khau-khac-hoan-toan", "10.0.0.3")).IsSuccess);
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM account"));
        Assert.Equal(hash, await _host.Scalar<string>("SELECT password_hash FROM account WHERE email = 'lan@minibox.vn'"));
    }

    [Fact(DisplayName = "Đăng ký quá nhiều lần từ một IP bị giới hạn tạm (khóa tăng dần); IP khác vẫn đăng ký được; hết khóa thì đăng ký lại được")]
    public async Task register_rate_limited_per_ip()
    {
        for (var i = 0; i < RegisterCustomerHandler.IpThreshold; i++)
            Assert.True((await Register($"spam{i}@minibox.vn", null, ip: "10.9.9.9")).IsSuccess);
        Assert.Equal(IdentityErrors.RegisterThrottled, (await Register("them@minibox.vn", null, ip: "10.9.9.9")).Error);
        Assert.True((await Register("khac-ip@minibox.vn", null, ip: "10.0.0.5")).IsSuccess);
        _time.Now += TimeSpan.FromHours(2);
        Assert.True((await Register("sau@minibox.vn", null, ip: "10.9.9.9")).IsSuccess);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM account WHERE email = 'them@minibox.vn'"));
    }

    [Fact(DisplayName = "ac247_3 Đăng nhập bằng số điện thoại bị từ chối khi cờ Auth:PhoneLogin tắt (mặc định)")]
    public async Task ac247_3_phone_login_rejected_when_flag_off()
    {
        Assert.True((await Register("lan@minibox.vn", null)).IsSuccess);
        foreach (var phone in new[] { "0912345678", "+84 912 345 678", "0912.345.678" })
            Assert.Equal(IdentityErrors.PhoneLoginDisabled, (await IdentityHost.Send<Result<TokenResponse>>(_api, new Login(phone, Password, "10.0.0.1"))).Error);
        Assert.True((await IdentityHost.Send<Result<TokenResponse>>(_api, new Login("lan@minibox.vn", Password, "10.0.0.1"))).IsSuccess);

        var enabled = _host.CreateApi(s => s.AddSingleton(new LoginFeatures(PhoneLogin: true)));
        var withFlag = await IdentityHost.Send<Result<TokenResponse>>(enabled, new Login("0912345678", Password, "10.0.0.1"));
        Assert.Equal(IdentityErrors.InvalidCredentials.Code, withFlag.Error.Code); // cờ bật: đi tiếp luồng thường (chưa có số điện thoại đăng nhập)
    }

    [Fact(DisplayName = "ac247_6 Đăng ký qua API phát identity.AccountRegistered.v1 (kind=customer) qua outbox tới exchange fanout; đăng ký trùng không phát")]
    public async Task ac247_6_account_registered_published()
    {
        const string queue = "register-capture";
        await using var conn = await new ConnectionFactory { Uri = new Uri(_host.RabbitMq) }.CreateConnectionAsync(Ct);
        await using var channel = await conn.CreateChannelAsync(cancellationToken: Ct);
        await channel.ExchangeDeclareAsync(IdentityMessaging.AccountRegisteredExchange, "fanout", durable: true, autoDelete: false, cancellationToken: Ct);
        await channel.QueueDeclareAsync(queue, durable: true, exclusive: false, autoDelete: false, cancellationToken: Ct);
        await channel.QueueBindAsync(queue, IdentityMessaging.AccountRegisteredExchange, "", cancellationToken: Ct);

        Assert.True((await Register("lan@minibox.vn", null)).IsSuccess);
        Assert.True((await Register("lan@minibox.vn", null, ip: "10.0.0.2")).IsSuccess);
        var id = await _host.Scalar<Guid>("SELECT id FROM account WHERE email = 'lan@minibox.vn'");

        var messages = new List<JsonElement>();
        for (var until = DateTime.UtcNow.AddSeconds(15); DateTime.UtcNow < until && messages.Count == 0; await Task.Delay(100, Ct))
            if (await channel.BasicGetAsync(queue, autoAck: true, Ct) is { } msg)
                messages.Add(JsonDocument.Parse(Encoding.UTF8.GetString(msg.Body.Span)).RootElement);
        await Task.Delay(1000, Ct);
        while (await channel.BasicGetAsync(queue, autoAck: true, Ct) is { } more)
            messages.Add(JsonDocument.Parse(Encoding.UTF8.GetString(more.Body.Span)).RootElement);

        var m = Assert.Single(messages);
        Assert.Equal((id, "customer"), (m.GetProperty("accountId").GetGuid(), m.GetProperty("kind").GetString()));
        Assert.Equal(1L, await _host.Scalar<long>($"SELECT count(*) FROM audit_log WHERE action = 'AccountRegistered' AND aggregate_id = '{id}'"));
    }
}
