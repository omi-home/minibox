using System.Net;
using System.Net.Http.Json;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.DependencyInjection;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Infrastructure;
using Minibox.Identity.Infrastructure.Integrations.Social;

namespace Minibox.Identity.IntegrationTests;

/// <summary>Đăng nhập Google/Facebook qua Api thật + PostgreSQL tạm, provider fake kiểm PKCE như thật (spec §3.3).</summary>
public sealed class SocialLoginTests : IAsyncLifetime
{
    const string Verifier = "verifier-0123456789-0123456789-0123456789-abc";
    const string RedirectUri = "https://shop.minibox.test/api/auth/oauth/google/callback";
    IdentityHost _host = null!;
    WebApplicationFactory<Program> _api = null!;

    static CancellationToken Ct => TestContext.Current.CancellationToken;

    public async ValueTask InitializeAsync()
    {
        _host = await IdentityHost.StartAsync();
        _api = _host.CreateApi();
    }

    public ValueTask DisposeAsync() => _host.DisposeAsync();

    Task<HttpResponseMessage> Login(string provider, string code, string verifier = Verifier)
    {
        var client = _api.CreateClient();
        client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString());
        return client.PostAsJsonAsync("/auth/social/login", new { provider, code, codeVerifier = verifier, redirectUri = RedirectUri }, Ct);
    }

    [Fact(DisplayName = "ac248_1 Đăng nhập Google/Facebook lần đầu với email mới tạo tài khoản khách (email đã xác minh, không mật khẩu) và mở phiên; lần sau vào lại đúng tài khoản")]
    public async Task ac248_1_first_social_login_with_new_email_creates_account()
    {
        var response = await Login("google", FakeExternalIdentityProvider.Code("g-123", "Lan@Gmail.com", Verifier));
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        var tokens = (await response.Content.ReadFromJsonAsync<TokenResponse>(Ct))!;
        Assert.Equal(["google"], tokens.AuthMethods);
        Assert.False(tokens.MfaRequired);
        Assert.Equal("customer|verified|nopwd|google:g-123",
            await _host.Scalar<string>("SELECT a.kind || '|' || CASE WHEN a.email_verified_at IS NULL THEN 'unverified' ELSE 'verified' END"
                + " || '|' || CASE WHEN a.password_hash IS NULL THEN 'nopwd' ELSE 'pwd' END || '|' || l.provider || ':' || l.subject"
                + " FROM account a JOIN external_login l ON l.account_id = a.id WHERE a.email = 'lan@gmail.com'"));

        Assert.Equal(HttpStatusCode.OK, (await Login("google", FakeExternalIdentityProvider.Code("g-123", "lan@gmail.com", Verifier))).StatusCode);
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM account"));

        Assert.Equal(HttpStatusCode.OK, (await Login("facebook", FakeExternalIdentityProvider.Code("fb-9", "minh@example.vn", Verifier))).StatusCode);
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM external_login WHERE provider = 'facebook' AND subject = 'fb-9'"));
    }

    [Fact(DisplayName = "Email provider trả về trùng tài khoản có sẵn: 409, không tạo tài khoản, không tự liên kết")]
    public async Task social_email_of_existing_account_is_not_merged()
    {
        await _host.Exec("INSERT INTO account (id, kind, email, password_hash) VALUES (gen_random_uuid(), 'customer', 'an@minibox.vn', 'x')");
        var response = await Login("google", FakeExternalIdentityProvider.Code("g-an", "AN@minibox.vn", Verifier));
        Assert.Equal(HttpStatusCode.Conflict, response.StatusCode);
        Assert.Contains("Identity.SocialEmailTaken", await response.Content.ReadAsStringAsync(Ct));
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM external_login"));
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM account"));
    }

    [Fact(DisplayName = "Từ chối: sai PKCE verifier (401), email chưa xác minh/không có (400), provider chưa bật (404), verifier sai dạng (400)")]
    public async Task social_login_rejections()
    {
        Assert.Equal(HttpStatusCode.Unauthorized,
            (await Login("google", FakeExternalIdentityProvider.Code("g-1", "a@b.vn", Verifier), Verifier.Replace('a', 'b'))).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest,
            (await Login("google", FakeExternalIdentityProvider.Code("g-2", "c@d.vn", Verifier, emailVerified: false))).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Login("facebook", FakeExternalIdentityProvider.Code("fb-3", null, Verifier))).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await Login("github", FakeExternalIdentityProvider.Code("gh-1", "e@f.vn", Verifier))).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Login("google", FakeExternalIdentityProvider.Code("g-4", "g@h.vn", "ngan"), "ngan")).StatusCode);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM account"));
    }
}

/// <summary>Chọn provider theo cấu hình và adapter Google/Facebook với HTTP giả (không cần container).</summary>
public sealed class SocialProviderTests
{
    static IConfiguration Config(params (string Key, string Value)[] values) =>
        new ConfigurationBuilder().AddInMemoryCollection(values.Select(v => new KeyValuePair<string, string?>(v.Key, v.Value))).Build();

    static List<IExternalIdentityProvider> Providers(IConfiguration config, bool production) =>
        [.. new ServiceCollection().AddIdentitySocialLogin(config, production).BuildServiceProvider().GetServices<IExternalIdentityProvider>()];

    [Fact(DisplayName = "Production từ chối khởi động nếu provider bật mà trỏ fake; bỏ trống = tắt; provider thật cần client id/secret")]
    public void provider_selection()
    {
        Assert.Throws<InvalidOperationException>(() => Providers(Config(("Auth:Social:Google:Provider", "fake")), production: true));
        Assert.Throws<InvalidOperationException>(() => Providers(Config(("Auth:Social:Facebook:Provider", "fake")), production: true));
        Assert.Throws<InvalidOperationException>(() => Providers(Config(("Auth:Social:Google:Provider", "google")), production: true));
        Assert.Throws<InvalidOperationException>(() => Providers(Config(("Auth:Social:Google:Provider", "github")), production: false));
        Assert.Empty(Providers(Config(), production: true));
        var real = Providers(Config(("Auth:Social:Google:Provider", "google"), ("Auth:Social:Google:ClientId", "id"), ("Auth:Social:Google:ClientSecret", "s"),
            ("Auth:Social:Facebook:Provider", "facebook"), ("Auth:Social:Facebook:ClientId", "id"), ("Auth:Social:Facebook:ClientSecret", "s")), production: true);
        Assert.Collection(real, p => Assert.IsType<GoogleIdentityProvider>(p), p => Assert.IsType<FacebookIdentityProvider>(p));
    }

    sealed class StubHandler(Func<HttpRequestMessage, string, HttpResponseMessage> respond) : HttpMessageHandler
    {
        public List<(HttpRequestMessage Request, string Body)> Calls { get; } = [];

        protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
        {
            var body = request.Content is null ? "" : await request.Content.ReadAsStringAsync(cancellationToken);
            Calls.Add((request, body));
            return respond(request, body);
        }
    }

    [Fact(DisplayName = "Adapter Google gửi code + code_verifier + redirect_uri tới endpoint token rồi đọc sub/email/email_verified từ userinfo")]
    public async Task google_adapter_exchanges_code_with_pkce()
    {
        var handler = new StubHandler((r, _) => r.RequestUri!.AbsolutePath == "/token"
            ? new HttpResponseMessage(HttpStatusCode.OK) { Content = JsonContent.Create(new { access_token = "at-1" }) }
            : new HttpResponseMessage(HttpStatusCode.OK) { Content = JsonContent.Create(new { sub = "g-1", email = "lan@gmail.com", email_verified = true }) });
        var identity = await new GoogleIdentityProvider(new HttpClient(handler), "cid", "secret").ExchangeAsync("c0de", "v3rifier", "https://x/cb", TestContext.Current.CancellationToken);
        Assert.Equal(new ExternalIdentity("g-1", "lan@gmail.com", true), identity);
        Assert.Equal("https://oauth2.googleapis.com/token", handler.Calls[0].Request.RequestUri!.ToString());
        Assert.Contains("code_verifier=v3rifier", handler.Calls[0].Body);
        Assert.Contains("redirect_uri=https%3A%2F%2Fx%2Fcb", handler.Calls[0].Body);
        Assert.Equal("Bearer at-1", handler.Calls[1].Request.Headers.Authorization!.ToString());
    }

    [Fact(DisplayName = "Adapter Facebook đọc id/email từ Graph /me; provider từ chối code thì trả null")]
    public async Task facebook_adapter_reads_me_and_handles_rejection()
    {
        var ok = new StubHandler((r, _) => r.RequestUri!.AbsolutePath.EndsWith("/access_token", StringComparison.Ordinal)
            ? new HttpResponseMessage(HttpStatusCode.OK) { Content = JsonContent.Create(new { access_token = "at-2" }) }
            : new HttpResponseMessage(HttpStatusCode.OK) { Content = JsonContent.Create(new { id = "fb-1", email = "minh@example.vn" }) });
        Assert.Equal(new ExternalIdentity("fb-1", "minh@example.vn", true),
            await new FacebookIdentityProvider(new HttpClient(ok), "cid", "s").ExchangeAsync("c", "v", "https://x/cb", TestContext.Current.CancellationToken));
        Assert.Contains("code_verifier=v", ok.Calls[0].Body);

        var rejected = new StubHandler((_, _) => new HttpResponseMessage(HttpStatusCode.BadRequest) { Content = JsonContent.Create(new { error = "invalid_grant" }) });
        Assert.Null(await new FacebookIdentityProvider(new HttpClient(rejected), "cid", "s").ExchangeAsync("c", "v", "https://x/cb", TestContext.Current.CancellationToken));
    }
}
