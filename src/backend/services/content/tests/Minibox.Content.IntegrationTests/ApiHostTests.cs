using System.Net;
using System.Net.Http.Headers;
using System.Net.Http.Json;
using System.Security.Cryptography;
using System.Text.Json;
using Microsoft.AspNetCore.Authentication.JwtBearer;
using Microsoft.AspNetCore.Hosting;
using Microsoft.AspNetCore.Mvc.Testing;
using Microsoft.AspNetCore.TestHost;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.IdentityModel.JsonWebTokens;
using Microsoft.IdentityModel.Protocols.OpenIdConnect;
using Microsoft.IdentityModel.Tokens;
using Minibox.BuildingBlocks.Application.Security;
using Minibox.Content.Application.Abstractions;
using NetVips;
using Npgsql;
using Testcontainers.PostgreSql;
using Testcontainers.RabbitMq;
using Wolverine.Persistence.Durability;

namespace Minibox.Content.IntegrationTests;

/// <summary>Api thật trên PostgreSQL + RabbitMQ tạm: --migrate, health, bảng Wolverine khớp cấu hình.</summary>
public sealed class ApiHostTests : IAsyncLifetime
{
    readonly PostgreSqlContainer _pg = new PostgreSqlBuilder("postgres:18-alpine").WithDatabase("minibox").Build();
    readonly RabbitMqContainer _mq = new RabbitMqBuilder("rabbitmq:4-alpine").Build();
    WebApplicationFactory<Program> _factory = null!;

    static CancellationToken Ct => TestContext.Current.CancellationToken;

    // Superuser của container tạm chỉ dùng trong test; môi trường thật dùng role content_app/content_migrator.
    // search_path như role migrator thật để migration không ghi nhầm vào schema public.
    string Connection => _pg.GetConnectionString() + ";Search Path=content";

    public async ValueTask InitializeAsync()
    {
        await Task.WhenAll(_pg.StartAsync(Ct), _mq.StartAsync(Ct));
        await using (var c = new NpgsqlConnection(_pg.GetConnectionString()))
        {
            await c.OpenAsync(Ct);
            await using var cmd = new NpgsqlCommand("CREATE SCHEMA content; CREATE ROLE content_app", c);
            await cmd.ExecuteNonQueryAsync(Ct);
        }
        Assert.Equal(0, Migrate());
        _factory = new WebApplicationFactory<Program>().WithWebHostBuilder(b => b
            .UseSetting("ConnectionStrings:App", Connection)
            .UseSetting("ConnectionStrings:RabbitMq", _mq.GetConnectionString())
            .UseSetting("Identity:Authority", Issuer)
            .ConfigureTestServices(s => s.PostConfigure<JwtBearerOptions>(JwtBearerDefaults.AuthenticationScheme, o =>
            {
                o.Authority = null;
                o.Configuration = new OpenIdConnectConfiguration { Issuer = Issuer };
                o.TokenValidationParameters.ValidIssuer = Issuer;
                o.TokenValidationParameters.IssuerSigningKey = SigningKey;
            })));
    }

    // Khoá ký giả lập identity: Api kiểm token bằng khoá này thay vì lấy JWKS qua HTTP.
    const string Issuer = "http://identity.test";
    static readonly ECDsaSecurityKey SigningKey = new(ECDsa.Create(ECCurve.NamedCurves.nistP256));

    static string Token(params string[] perms) => new JsonWebTokenHandler().CreateToken(new SecurityTokenDescriptor
    {
        Issuer = Issuer,
        Audience = AccessTokenClaims.Audience,
        Expires = DateTime.UtcNow.AddHours(1),
        SigningCredentials = new SigningCredentials(SigningKey, SecurityAlgorithms.EcdsaSha256),
        Claims = new Dictionary<string, object>
        {
            [AccessTokenClaims.Subject] = "staff-1",
            [AccessTokenClaims.Kind] = "staff",
            [AccessTokenClaims.Permissions] = JsonSerializer.SerializeToElement(new Dictionary<string, string[]> { ["*"] = perms }),
            [AccessTokenClaims.AuthTime] = DateTimeOffset.UtcNow.ToUnixTimeSeconds(),
            [AccessTokenClaims.AuthMethods] = new[] { "pwd", "mfa" },
        },
    });

    public async ValueTask DisposeAsync()
    {
        await _factory.DisposeAsync();
        await Task.WhenAll(_pg.DisposeAsync().AsTask(), _mq.DisposeAsync().AsTask());
    }

    int Migrate()
    {
        Environment.SetEnvironmentVariable(Program.MigratorConnectionVariable, Connection);
        try
        {
            return (int)typeof(Program).Assembly.EntryPoint!.Invoke(null, [new[] { "--migrate" }])!;
        }
        finally
        {
            Environment.SetEnvironmentVariable(Program.MigratorConnectionVariable, null);
        }
    }

    [Theory(DisplayName = "Api trả 200 ở /health/live và /health/ready khi PostgreSQL sẵn sàng")]
    [InlineData("/health/live")]
    [InlineData("/health/ready")]
    public async Task health_endpoints_ok(string path) =>
        Assert.Equal(HttpStatusCode.OK, (await _factory.CreateClient().GetAsync(path, Ct)).StatusCode);

    [Fact(DisplayName = "--migrate chạy lại lần hai vẫn thoát mã 0 (migration đã áp bỏ qua)")]
    public void migrate_is_rerunnable() => Assert.Equal(0, Migrate());

    [Fact(DisplayName = "Bảng Wolverine do migration 0003_wolverine.sql tạo khớp cấu hình Wolverine hiện tại")]
    public async Task wolverine_tables_match_configuration()
    {
        var store = (Weasel.Core.Migrations.IDatabase)_factory.Services.GetRequiredService<IMessageStore>();
        await store.AssertDatabaseMatchesConfigurationAsync(Ct);
    }

    // ---- Media công khai (#498) ----

    record TicketBody(Guid Id, Uri Url, string ContentType);

    record RenditionBody(int Width, int Height, string Format, string Path, long Size);

    record MediaBody(Guid Id, string Status, string? RejectReason, int? Width, int? Height, RenditionBody[] Renditions);

    [Fact(DisplayName = "ac243_2: ảnh tải qua presigned PUT vào quarantine/, xử lý nền thành các kích thước AVIF/WebP/JPEG ở public/<sha256 nội dung>; ảnh hỏng bị từ chối")]
    public async Task ac243_2_upload_processed_into_hashed_renditions()
    {
        await using var seaweed = new DotNet.Testcontainers.Builders.ContainerBuilder("chrislusf/seaweedfs:4.55")
            .WithCommand("server", "-dir=/data", "-s3", "-s3.port=8333")
            .WithPortBinding(8333, true)
            .WithWaitStrategy(DotNet.Testcontainers.Builders.Wait.ForUnixContainer().UntilHttpRequestIsSucceeded(r => r.ForPort(8333).ForPath("/healthz")))
            .Build();
        await seaweed.StartAsync(Ct);
        var s3 = $"http://{seaweed.Hostname}:{seaweed.GetMappedPublicPort(8333)}";
        using var raw = new HttpClient(); // SeaweedFS tạm chưa cấu hình identity: thao tác S3 trần không cần chữ ký
        var deadline = DateTime.UtcNow.AddSeconds(60);
        while ((await raw.PutAsync($"{s3}/{ContentMedia.Bucket}", null, Ct)).StatusCode is not (HttpStatusCode.OK or HttpStatusCode.Conflict) && DateTime.UtcNow < deadline)
            await Task.Delay(500, Ct);
        await using var host = _factory.WithWebHostBuilder(b => b
            .UseSetting("Storage:ServiceUrl", s3).UseSetting("Storage:AccessKey", "test").UseSetting("Storage:SecretKey", "test"));
        HttpClient Api(string? token = null)
        {
            var client = host.CreateClient();
            client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString("N"));
            client.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", token ?? Token(ContentPermissions.MediaManage));
            return client;
        }

        async Task<MediaBody> Upload(byte[] content, string contentType)
        {
            var response = await Api().PostAsJsonAsync("/admin/media", new { fileName = "anh", contentType, size = content.Length }, Ct);
            Assert.Equal(HttpStatusCode.OK, response.StatusCode);
            var ticket = (await response.Content.ReadFromJsonAsync<TicketBody>(Ct))!;
            Assert.Contains($"/{ContentMedia.Bucket}/quarantine/{ticket.Id}?", ticket.Url.ToString());
            using var body = new ByteArrayContent(content);
            body.Headers.ContentType = new MediaTypeHeaderValue(ticket.ContentType);
            Assert.Equal(HttpStatusCode.OK, (await raw.PutAsync(ticket.Url, body, Ct)).StatusCode);
            Assert.Equal(HttpStatusCode.NoContent, (await Api().PostAsync($"/admin/media/{ticket.Id}/complete", null, Ct)).StatusCode);
            var until = DateTime.UtcNow.AddSeconds(60);
            MediaBody state;
            while ((state = (await Api().GetFromJsonAsync<MediaBody>($"/admin/media/{ticket.Id}", Ct))!).Status == "processing" && DateTime.UtcNow < until)
                await Task.Delay(200, Ct);
            return state;
        }

        using var red = Image.Black(900, 600).Linear([1.0, 1.0, 1.0], [200.0, 30.0, 30.0]).Cast(Enums.BandFormat.Uchar);
        var ok = await Upload(red.PngsaveBuffer(), "image/png");
        Assert.Equal(("ready", 900, 600), (ok.Status, ok.Width, ok.Height));
        Assert.Equal([320, 640, 900], ok.Renditions.Select(r => r.Width).Distinct());
        Assert.Equal(9, ok.Renditions.Length);
        foreach (var r in ok.Renditions)
        {
            Assert.Matches(@"^/media/[0-9a-f]{64}\.(avif|webp|jpg)$", r.Path);
            var stored = await raw.GetAsync($"{s3}/{ContentMedia.Bucket}/public/{r.Path["/media/".Length..]}", Ct);
            Assert.Equal(HttpStatusCode.OK, stored.StatusCode);
            var bytes = await stored.Content.ReadAsByteArrayAsync(Ct);
            Assert.Equal(r.Path[7..71], Convert.ToHexStringLower(SHA256.HashData(bytes))); // tên = hash nội dung
            Assert.Equal(r.Format == "jpeg" ? "image/jpeg" : $"image/{r.Format}", stored.Content.Headers.ContentType?.MediaType);
        }
        Assert.Equal(HttpStatusCode.NotFound, (await raw.GetAsync($"{s3}/{ContentMedia.Bucket}/quarantine/{ok.Id}", Ct)).StatusCode);

        var broken = await Upload([0x89, (byte)'P', (byte)'N', (byte)'G', 0x0D, 0x0A, 0x1A, 0x0A, .. "broken"u8], "image/png");
        Assert.Equal(("rejected", "undecodable"), (broken.Status, broken.RejectReason));
        Assert.Empty(broken.Renditions);
        Assert.Equal(HttpStatusCode.NotFound, (await raw.GetAsync($"{s3}/{ContentMedia.Bucket}/originals/{broken.Id}", Ct)).StatusCode);

        Assert.Equal(HttpStatusCode.BadRequest, (await Api().PostAsJsonAsync("/admin/media", new { fileName = "a.svg", contentType = "image/svg+xml", size = 10 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Api(Token("content.post.manage")).PostAsJsonAsync("/admin/media",
            new { fileName = "a.png", contentType = "image/png", size = 10 }, Ct)).StatusCode);
    }
}
