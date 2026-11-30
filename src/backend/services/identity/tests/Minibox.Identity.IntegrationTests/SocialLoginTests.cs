using System.Net;
using System.Net.Http.Headers;
using System.Net.Http.Json;
using System.Text.Json;
using System.Text.RegularExpressions;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.DependencyInjection;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Application.Features.Sessions;
using Minibox.Identity.Infrastructure;
using Minibox.Identity.Infrastructure.Integrations.Email;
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

    async Task<HttpResponseMessage> Send(HttpMethod method, string path, object? body = null, string? bearer = null)
    {
        var client = _api.CreateClient();
        client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString());
        if (bearer is not null)
            client.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", bearer);
        return await client.SendAsync(new HttpRequestMessage(method, path) { Content = body is null ? null : JsonContent.Create(body) }, Ct);
    }

    Task<HttpResponseMessage> Post(string path, object? body, string? bearer = null) => Send(HttpMethod.Post, path, body, bearer);

    /// <summary>Tài khoản mật khẩu có sẵn.</summary>
    async Task<Guid> ExistingAccount(string email = "an@minibox.vn")
    {
        var id = Guid.CreateVersion7();
        await _host.Exec($"INSERT INTO account (id, kind, email, password_hash, email_verified_at) VALUES ('{id}', 'customer', '{email}', 'x', now())");
        return id;
    }

    /// <summary>Đăng nhập Google với email trùng: trả 409 kèm link token ở <c>details[0]</c>.</summary>
    async Task<string> LinkToken(string subject = "g-an", string email = "AN@minibox.vn")
    {
        var response = await Login("google", FakeExternalIdentityProvider.Code(subject, email, Verifier));
        Assert.Equal(HttpStatusCode.Conflict, response.StatusCode);
        var problem = await response.Content.ReadFromJsonAsync<JsonElement>(Ct);
        Assert.Equal("Identity.SocialEmailTaken", problem.GetProperty("code").GetString());
        return problem.GetProperty("details")[0].GetString()!;
    }

    string Bearer(Guid accountId, TimeSpan authAge, params string[] amr) =>
        _api.Services.GetRequiredService<IAccessTokenIssuer>()
            .Issue(new AccessTokenRequest(accountId.ToString(), "customer", new Dictionary<string, IReadOnlyCollection<string>>(), DateTimeOffset.UtcNow - authAge,
                amr.Length == 0 ? ["pwd"] : amr)).Token;

    string LastCode(string email) =>
        Regex.Match(_api.Services.GetRequiredService<FakeEmailSender>().Sent.Last(m => m.To == email).Body, @"\b\d{6}\b").Value;

    [Fact(DisplayName = "ac248_2 Email provider trả về trùng tài khoản có sẵn: 409 kèm link token, không tạo tài khoản, không tự liên kết")]
    public async Task ac248_2_social_email_of_existing_account_is_not_merged()
    {
        await ExistingAccount();
        var token = await LinkToken();
        Assert.True(token.Length >= 43);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM external_login"));
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM account"));
        // Chưa xác minh: đăng nhập lại vẫn 409, mã sai không liên kết.
        await LinkToken();
        Assert.Equal(HttpStatusCode.BadRequest, (await Post("/auth/social/link/verify", new { linkToken = token, code = "000000" })).StatusCode);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM external_login"));
    }

    [Fact(DisplayName = "ac248_3 Sau xác minh bằng mã gửi email của tài khoản cũ: liên kết, mở phiên tài khoản cũ; tài khoản có cả mật khẩu và Google")]
    public async Task ac248_3_link_after_email_code()
    {
        var id = await ExistingAccount();
        var token = await LinkToken();
        Assert.Equal(HttpStatusCode.NoContent, (await Post("/auth/social/link/code", new { linkToken = token })).StatusCode);
        var code = LastCode("an@minibox.vn");
        Assert.Equal(6, code.Length);

        var response = await Post("/auth/social/link/verify", new { linkToken = token, code });
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        Assert.Equal(["google"], (await response.Content.ReadFromJsonAsync<TokenResponse>(Ct))!.AuthMethods);
        Assert.Equal($"{id}|pwd|google:g-an", await _host.Scalar<string>(
            "SELECT a.id || '|' || CASE WHEN a.password_hash IS NULL THEN 'nopwd' ELSE 'pwd' END || '|' || l.provider || ':' || l.subject"
            + " FROM account a JOIN external_login l ON l.account_id = a.id"));
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM audit_log WHERE action = 'ExternalLoginLinked'"));
        // Lần sau đăng nhập Google vào thẳng tài khoản cũ; token đã dùng hết hiệu lực.
        Assert.Equal(HttpStatusCode.OK, (await Login("google", FakeExternalIdentityProvider.Code("g-an", "an@minibox.vn", Verifier))).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Post("/auth/social/link/verify", new { linkToken = token, code })).StatusCode);
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM account"));
    }

    [Fact(DisplayName = "ac248_3 Liên kết bằng cách đăng nhập tài khoản cũ: phiên mới của đúng tài khoản liên kết được; tài khoản khác, phiên cũ, chưa đăng nhập bị từ chối")]
    public async Task ac248_3_link_after_signing_in_existing_account()
    {
        var id = await ExistingAccount();
        var other = await ExistingAccount("binh@minibox.vn");
        var token = await LinkToken();

        Assert.Equal(HttpStatusCode.BadRequest, (await Post("/auth/social/link", new { linkToken = token }, Bearer(other, TimeSpan.Zero))).StatusCode);
        Assert.Equal(HttpStatusCode.Unauthorized, (await Post("/auth/social/link", new { linkToken = token }, Bearer(id, TimeSpan.FromMinutes(10)))).StatusCode);
        Assert.Equal(HttpStatusCode.Unauthorized, (await Post("/auth/social/link", new { linkToken = token })).StatusCode);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM external_login"));

        Assert.Equal(HttpStatusCode.NoContent, (await Post("/auth/social/link", new { linkToken = token }, Bearer(id, TimeSpan.Zero))).StatusCode);
        Assert.Equal(id, await _host.Scalar<Guid>("SELECT account_id FROM external_login WHERE provider = 'google' AND subject = 'g-an'"));
    }

    [Fact(DisplayName = "ac248_3 Chống chiếm trước: tài khoản mật khẩu chưa xác minh email không liên kết qua đăng nhập; qua mã email thì xác minh email, xoá mật khẩu đặt trước và thu hồi mọi phiên")]
    public async Task ac248_3_unverified_account_is_not_hijackable()
    {
        var id = Guid.CreateVersion7();
        await _host.Exec($"INSERT INTO account (id, kind, email, password_hash) VALUES ('{id}', 'customer', 'nan-nhan@gmail.com', 'mat-khau-ke-gian')");
        var attacker = await IdentityHost.OpenSession(_api, id, "pwd");
        var token = await LinkToken("g-victim", "nan-nhan@gmail.com");

        // Kẻ đăng ký trước đăng nhập bằng mật khẩu của hắn để liên kết Google của nạn nhân: từ chối.
        Assert.Equal(HttpStatusCode.BadRequest, (await Post("/auth/social/link", new { linkToken = token }, Bearer(id, TimeSpan.Zero))).StatusCode);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM external_login"));

        // Chủ email thật nhận mã: liên kết, email thành đã xác minh, mật khẩu đặt trước bị xoá, phiên cũ bị thu hồi.
        Assert.Equal(HttpStatusCode.NoContent, (await Post("/auth/social/link/code", new { linkToken = token })).StatusCode);
        Assert.Equal(HttpStatusCode.OK, (await Post("/auth/social/link/verify", new { linkToken = token, code = LastCode("nan-nhan@gmail.com") })).StatusCode);
        Assert.Equal("verified|nopwd|google", await _host.Scalar<string>(
            "SELECT CASE WHEN a.email_verified_at IS NULL THEN 'unverified' ELSE 'verified' END || '|' || CASE WHEN a.password_hash IS NULL THEN 'nopwd' ELSE 'pwd' END"
            + " || '|' || l.provider FROM account a JOIN external_login l ON l.account_id = a.id"));
        Assert.Equal(HttpStatusCode.Unauthorized, (await Post("/auth/refresh", new { refreshToken = attacker.RefreshToken })).StatusCode);
    }

    [Fact(DisplayName = "ac248_3 Mã email sai 5 lần thì huỷ yêu cầu liên kết; gửi mã quá 5 lần mỗi yêu cầu bị từ chối")]
    public async Task ac248_3_link_code_attempts_are_limited()
    {
        await ExistingAccount();
        var token = await LinkToken();
        Assert.Equal(HttpStatusCode.NoContent, (await Post("/auth/social/link/code", new { linkToken = token })).StatusCode);
        var code = LastCode("an@minibox.vn");
        var wrong = code == "000000" ? "111111" : "000000";
        for (var i = 0; i < 5; i++)
            Assert.Equal(HttpStatusCode.BadRequest, (await Post("/auth/social/link/verify", new { linkToken = token, code = wrong })).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Post("/auth/social/link/verify", new { linkToken = token, code })).StatusCode);

        var again = await LinkToken();
        for (var i = 0; i < 5; i++)
            Assert.Equal(HttpStatusCode.NoContent, (await Post("/auth/social/link/code", new { linkToken = again })).StatusCode);
        Assert.Equal(HttpStatusCode.UnprocessableEntity, (await Post("/auth/social/link/code", new { linkToken = again })).StatusCode);
        Assert.Equal(0L, await _host.Scalar<long>("SELECT count(*) FROM external_login"));
    }

    [Fact(DisplayName = "ac248_4 Gỡ liên kết cần xác thực lại (phiên quá 5 phút 401 step_up_required) và phải còn ít nhất một cách đăng nhập")]
    public async Task ac248_4_unlink_requires_reauthentication()
    {
        var login = await Login("google", FakeExternalIdentityProvider.Code("g-1", "lan@gmail.com", Verifier));
        var id = await _host.Scalar<Guid>("SELECT id FROM account WHERE email = 'lan@gmail.com'");
        await _host.Exec($"INSERT INTO external_login (provider, subject, account_id) VALUES ('facebook', 'fb-1', '{id}')");

        var stale = await Send(HttpMethod.Delete, "/auth/social/google", bearer: Bearer(id, TimeSpan.FromMinutes(10), "google"));
        Assert.Equal(HttpStatusCode.Unauthorized, stale.StatusCode);
        Assert.Contains("step_up_required", await stale.Content.ReadAsStringAsync(Ct));
        Assert.Equal(HttpStatusCode.Unauthorized, (await Send(HttpMethod.Delete, "/auth/social/google")).StatusCode);

        var fresh = (await login.Content.ReadFromJsonAsync<TokenResponse>(Ct))!.AccessToken;
        Assert.Equal(HttpStatusCode.NoContent, (await Send(HttpMethod.Delete, "/auth/social/google", bearer: fresh)).StatusCode);
        Assert.Equal(["facebook"], await _host.Strings("SELECT provider FROM external_login"));
        Assert.Equal(1L, await _host.Scalar<long>("SELECT count(*) FROM audit_log WHERE action = 'ExternalLoginUnlinked'"));

        var last = await Send(HttpMethod.Delete, "/auth/social/facebook", bearer: fresh);
        Assert.Equal(HttpStatusCode.Conflict, last.StatusCode);
        Assert.Contains("Identity.LastLoginMethod", await last.Content.ReadAsStringAsync(Ct));
        Assert.Equal(HttpStatusCode.NotFound, (await Send(HttpMethod.Delete, "/auth/social/google", bearer: fresh)).StatusCode);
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
