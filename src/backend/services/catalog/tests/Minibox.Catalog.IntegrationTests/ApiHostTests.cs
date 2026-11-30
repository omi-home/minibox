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
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Application.Security;
using Minibox.BuildingBlocks.Infrastructure.Localization;
using Minibox.Catalog.Application;
using Minibox.Catalog.Application.Features.Categories.Queries.GetCategoryTree;
using Minibox.Catalog.Application.Features.Categories.Queries.ListCategoryTree;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Taxa.Queries.GetTaxa;
using Minibox.Catalog.Infrastructure.Messaging;
using Npgsql;
using Testcontainers.PostgreSql;
using Testcontainers.RabbitMq;
using Wolverine;
using Wolverine.Persistence.Durability;
using Wolverine.RabbitMQ;

namespace Minibox.Catalog.IntegrationTests;

/// <summary>Api thật trên PostgreSQL + RabbitMQ tạm: --migrate, health, bảng Wolverine khớp cấu hình, bản sao locale.</summary>
public sealed class ApiHostTests : IAsyncLifetime
{
    readonly PostgreSqlContainer _pg = new PostgreSqlBuilder("postgres:18-alpine").WithDatabase("minibox").Build();
    readonly RabbitMqContainer _mq = new RabbitMqBuilder("rabbitmq:4-alpine").Build();
    WebApplicationFactory<Program> _factory = null!;

    static CancellationToken Ct => TestContext.Current.CancellationToken;

    // Superuser của container tạm chỉ dùng trong test; môi trường thật dùng role catalog_app/catalog_migrator.
    // search_path như role migrator thật để migration không ghi schema rơi vào catalog; unaccent/pg_trgm đặt cùng schema để tên không qualify tìm thấy như schema extensions của bootstrap.
    string Connection => _pg.GetConnectionString() + ";Search Path=catalog";

    public async ValueTask InitializeAsync()
    {
        await Task.WhenAll(_pg.StartAsync(Ct), _mq.StartAsync(Ct));
        await using (var c = new NpgsqlConnection(_pg.GetConnectionString()))
        {
            await c.OpenAsync(Ct);
            await using var cmd = new NpgsqlCommand("CREATE SCHEMA catalog; CREATE ROLE catalog_app; CREATE EXTENSION unaccent SCHEMA catalog; CREATE EXTENSION pg_trgm SCHEMA catalog", c);
            await cmd.ExecuteNonQueryAsync(Ct);
        }
        Assert.Equal(0, Migrate());
        _factory = new WebApplicationFactory<Program>().WithWebHostBuilder(b => b
            .UseSetting("ConnectionStrings:App", Connection)
            .UseSetting("ConnectionStrings:RabbitMq", _mq.GetConnectionString())
            .UseSetting("Identity:Authority", Issuer)
            // Thay localization phát sự kiện: cùng exchange fanout mà localization dùng thật.
            .ConfigureServices(s => s.ConfigureWolverine(o => o.PublishMessage<LocaleChangedMessage>()
                .ToRabbitExchange(LocaleReplicaSetup.LocaleChangedExchange, e => e.ExchangeType = ExchangeType.Fanout)))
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

    async Task<IReadOnlyList<string>> Chain(string locale)
    {
        await using var scope = _factory.Services.CreateAsyncScope();
        return await scope.ServiceProvider.GetRequiredService<ILocaleReplica>().ChainAsync(locale, Ct);
    }

    [Fact(DisplayName = "#483: catalog có bản sao locale seed vi/en, cập nhật khi nhận localization.LocaleChanged.v1")]
    public async Task locale_replica_follows_locale_changed()
    {
        Assert.Equal(["en", "vi"], await Chain("en"));
        Assert.Equal(["vi"], await Chain("ja"));

        await using (var scope = _factory.Services.CreateAsyncScope())
            await scope.ServiceProvider.GetRequiredService<IMessageBus>().PublishAsync(new LocaleChangedMessage("ja", "日本語", true, 2, "en"));

        var deadline = DateTime.UtcNow + TimeSpan.FromSeconds(30);
        IReadOnlyList<string> chain;
        while ((chain = await Chain("ja")).Count == 1 && DateTime.UtcNow < deadline)
            await Task.Delay(200, Ct);
        Assert.Equal(["ja", "en", "vi"], chain);
    }

    // ---- Danh mục (#484) ----

    static string Token(params string[] perms) => TokenFor("staff-1", perms);

    static string TokenFor(string subject, params string[] perms) => new JsonWebTokenHandler().CreateToken(new SecurityTokenDescriptor
    {
        Issuer = Issuer,
        Audience = AccessTokenClaims.Audience,
        // Token tạo một lần (static) cho cả lớp test; hạn phải dài hơn thời gian chạy cả lớp trên CI (> 7 phút).
        Expires = DateTime.UtcNow.AddHours(1),
        SigningCredentials = new SigningCredentials(SigningKey, SecurityAlgorithms.EcdsaSha256),
        Claims = new Dictionary<string, object>
        {
            [AccessTokenClaims.Subject] = subject,
            [AccessTokenClaims.Kind] = "staff",
            [AccessTokenClaims.Permissions] = JsonSerializer.SerializeToElement(new Dictionary<string, string[]> { ["*"] = perms }),
            [AccessTokenClaims.AuthTime] = DateTimeOffset.UtcNow.ToUnixTimeSeconds(),
            [AccessTokenClaims.AuthMethods] = new[] { "pwd", "mfa" },
        },
    });

    static readonly string Manager = Token(CatalogPermissions.CategoryManage);

    HttpClient Client(string? token = null)
    {
        var client = _factory.CreateClient();
        client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString("N"));
        if (token is not null)
            client.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", token);
        return client;
    }

    static object[] Texts(string vi, string? en = null) => en is null
        ? [new { locale = "vi", name = vi, slug = vi }]
        : [new { locale = "vi", name = vi, slug = vi }, new { locale = "en", name = en, description = "EN", slug = en }];

    async Task<Guid> Create(string vi, Guid? parentId = null, string? en = null)
    {
        var response = await Client(Manager).PostAsJsonAsync("/admin/categories", new { parentId, sortOrder = 0, translations = Texts(vi, en) }, Ct);
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        return await response.Content.ReadFromJsonAsync<Guid>(Ct);
    }

    async Task<CategoryAdminNode> Admin(Guid id)
    {
        var tree = (await Client(Manager).GetFromJsonAsync<CategoryAdminNode[]>("/admin/categories", Ct))!;
        static IEnumerable<CategoryAdminNode> All(IEnumerable<CategoryAdminNode> nodes) => nodes.SelectMany(n => All(n.Children).Prepend(n));
        return All(tree).Single(n => n.Id == id);
    }

    async Task<HttpStatusCode> Move(Guid id, Guid? parentId, string? token = null) =>
        (await Client(token ?? Manager).PutAsJsonAsync($"/admin/categories/{id}/parent", new { parentId, version = (await Admin(id)).Version }, Ct)).StatusCode;

    [Fact(DisplayName = "ac236_1: danh mục lồng nhiều cấp qua API; chuyển vào chính nó hoặc vào cháu bị 400, cây không đổi")]
    public async Task ac236_1_nested_categories_reject_cycle()
    {
        var root = await Create("c1-goc");
        var child = await Create("c1-con", root);
        var grandchild = await Create("c1-chau", child);

        Assert.Equal(HttpStatusCode.BadRequest, await Move(root, grandchild));
        Assert.Equal(HttpStatusCode.BadRequest, await Move(root, root));
        Assert.Null((await Admin(root)).ParentId);
        Assert.Equal(child, Assert.Single((await Admin(root)).Children).Id);

        Assert.Equal(HttpStatusCode.NoContent, await Move(grandchild, root));
        Assert.Equal(2, (await Admin(root)).Children.Length);
        Assert.Equal(HttpStatusCode.NotFound, await Move(child, Guid.CreateVersion7()));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM audit_log WHERE action = 'CategoryMoved' AND aggregate_id = '{grandchild}'"));
    }

    [Fact(DisplayName = "ac236_4: chưa đăng nhập 401, thiếu quyền catalog.category.manage 403 cho mọi thao tác ghi và cây quản trị")]
    public async Task ac236_4_category_writes_require_permission()
    {
        var id = await Create("c4-goc");
        var other = Token(CatalogPermissions.ProductManage);
        Assert.Equal(HttpStatusCode.Unauthorized, (await Client().PostAsJsonAsync("/admin/categories", new { sortOrder = 0, translations = Texts("c4-x") }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PostAsJsonAsync("/admin/categories", new { sortOrder = 0, translations = Texts("c4-x") }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PutAsJsonAsync($"/admin/categories/{id}", new { sortOrder = 0, translations = Texts("c4-y"), version = 0 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, await Move(id, null, other));
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).DeleteAsync($"/admin/categories/{id}?version=0", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).GetAsync("/admin/categories", Ct)).StatusCode);
        Assert.Equal(0L, await Scalar("SELECT count(*) FROM category_translation WHERE slug IN ('c4-x', 'c4-y')"));
    }

    [Fact(DisplayName = "Đổi slug lưu lịch sử; slug trùng cùng locale 409; sai version 409; cây công khai theo locale có fallback vi; xóa mềm ẩn khỏi cây công khai, còn con thì 422")]
    public async Task slug_history_public_tree_and_archive()
    {
        var root = await Create("c5-den", en: "c5-lamps");
        var child = await Create("c5-den-ngu", root);
        var client = Client(Manager);
        var version = (await Admin(root)).Version;

        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/categories/{root}", new { sortOrder = 0, translations = Texts("c5-den-ngu"), version }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NoContent, (await client.PutAsJsonAsync($"/admin/categories/{root}", new { sortOrder = 0, translations = Texts("c5-den-moi", "c5-lamps"), version }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/categories/{root}", new { sortOrder = 0, translations = Texts("c5-den-x"), version }, Ct)).StatusCode);
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM category_slug_history WHERE category_id = '{root}' AND locale = 'vi' AND slug = 'c5-den'"));

        var en = (await Client().GetFromJsonAsync<CategoryTreeNode[]>("/categories?locale=en", Ct))!.Single(n => n.Id == root);
        Assert.Equal(("en", "c5-lamps", "EN"), (en.Locale, en.Slug, en.Description));
        Assert.Equal(("vi", "c5-den-ngu"), (Assert.Single(en.Children).Locale, en.Children[0].Slug));
        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync("/categories?locale=EN!", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync("/categories?locale=vi%0A", Ct)).StatusCode); // 236.8
        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync("/tags?locale=vi%0A", Ct)).StatusCode);

        Assert.Equal(HttpStatusCode.UnprocessableEntity, (await client.DeleteAsync($"/admin/categories/{root}?version={(await Admin(root)).Version}", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NoContent, (await client.DeleteAsync($"/admin/categories/{child}?version={(await Admin(child)).Version}", Ct)).StatusCode);
        Assert.Empty((await Client().GetFromJsonAsync<CategoryTreeNode[]>("/categories?locale=vi", Ct))!.Single(n => n.Id == root).Children);
        Assert.True((await Admin(child)).Archived);
        Assert.Equal(HttpStatusCode.NotFound, (await client.PostAsJsonAsync("/admin/categories", new { parentId = child, sortOrder = 0, translations = Texts("c5-moi") }, Ct)).StatusCode);
    }

    // ---- Bộ sưu tập và thẻ (#485) ----

    static readonly string Curator = Token(CatalogPermissions.CollectionManage);

    async Task<Guid> CreateTaxon(string path, string vi, string? en = null)
    {
        var response = await Client(Curator).PostAsJsonAsync($"/admin/{path}", new { sortOrder = 0, translations = Texts(vi, en) }, Ct);
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        return await response.Content.ReadFromJsonAsync<Guid>(Ct);
    }

    async Task<HttpStatusCode> SetTaxa(Guid product, string path, params Guid[] ids) =>
        (await Client(Curator).PutAsJsonAsync($"/admin/products/{product}/{path}", new { ids }, Ct)).StatusCode;

    async Task<long> TaxonVersion(string path, Guid id) =>
        (await Client(Curator).GetFromJsonAsync<TaxonAdminRow[]>($"/admin/{path}", Ct))!.Single(r => r.Id == id).Version;

    [Fact(DisplayName = "ac236_2: một sản phẩm thuộc nhiều bộ sưu tập và nhiều thẻ; đổi bộ sưu tập không đụng thẻ; danh mục độc lập")]
    public async Task ac236_2_product_in_many_collections_and_tags()
    {
        var product = await NewProduct("t2-sp");
        var (a, b) = (await CreateTaxon("collections", "t2-qua-tang"), await CreateTaxon("collections", "t2-ban-chay"));
        var (x, y) = (await CreateTaxon("tags", "t2-de-cham"), await CreateTaxon("tags", "t2-trong-nha"));
        var category = await Create("t2-den");

        Assert.Equal(HttpStatusCode.NoContent, await SetTaxa(product, "collections", a, b));
        Assert.Equal(HttpStatusCode.NoContent, await SetTaxa(product, "tags", x, y, y));
        Assert.Equal(4L, await Scalar($"SELECT count(*) FROM product_taxon WHERE product_id = '{product}'"));

        Assert.Equal(HttpStatusCode.NoContent, await SetTaxa(product, "collections", b));
        Assert.Equal(3L, await Scalar($"SELECT count(*) FROM product_taxon WHERE product_id = '{product}'"));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM product_taxon WHERE product_id = '{product}' AND taxon_id = '{b}'"));

        // Thẻ không gắn vào chỗ bộ sưu tập, Id danh mục không phải taxon, taxon đã xóa không gắn được: 404, dữ liệu không đổi.
        Assert.Equal(HttpStatusCode.NotFound, await SetTaxa(product, "collections", x));
        Assert.Equal(HttpStatusCode.NotFound, await SetTaxa(product, "collections", category));
        Assert.Equal(HttpStatusCode.NoContent, (await Client(Curator).DeleteAsync($"/admin/collections/{a}?version={await TaxonVersion("collections", a)}", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, await SetTaxa(product, "collections", a, b));
        Assert.Equal(3L, await Scalar($"SELECT count(*) FROM product_taxon WHERE product_id = '{product}'"));

        Assert.Equal(HttpStatusCode.NoContent, await SetTaxa(product, "tags"));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM product_taxon WHERE product_id = '{product}'"));
        Assert.Equal(4L, await Scalar($"SELECT count(*) FROM audit_log WHERE action = 'ProductTaxaChanged' AND aggregate_id = '{product}'"));
        Assert.Equal(HttpStatusCode.NotFound, await SetTaxa(Guid.CreateVersion7(), "tags", x));
    }

    [Fact(DisplayName = "ac236_4: thiếu quyền catalog.collection.manage 403 cho mọi thao tác ghi bộ sưu tập/thẻ và danh sách quản trị; 401 khi chưa đăng nhập")]
    public async Task ac236_4_taxon_writes_require_permission()
    {
        var id = await CreateTaxon("collections", "t4-goc");
        var other = Manager; // có catalog.category.manage nhưng không có catalog.collection.manage
        Assert.Equal(HttpStatusCode.Unauthorized, (await Client().PostAsJsonAsync("/admin/tags", new { sortOrder = 0, translations = Texts("t4-x") }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PostAsJsonAsync("/admin/tags", new { sortOrder = 0, translations = Texts("t4-x") }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PutAsJsonAsync($"/admin/collections/{id}", new { sortOrder = 0, translations = Texts("t4-y"), version = 0 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).DeleteAsync($"/admin/collections/{id}?version=0", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PutAsJsonAsync($"/admin/products/{Guid.CreateVersion7()}/collections", new { ids = new[] { id } }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).GetAsync("/admin/tags", Ct)).StatusCode);
        Assert.Equal(0L, await Scalar("SELECT count(*) FROM taxon_translation WHERE slug IN ('t4-x', 't4-y')"));
    }

    [Fact(DisplayName = "Bộ sưu tập: đổi slug lưu lịch sử, slug trùng cùng locale 409 (kể cả với thẻ), sai loại 404; danh sách công khai theo locale có fallback vi, ẩn đã xóa")]
    public async Task taxon_slug_history_and_public_list()
    {
        var id = await CreateTaxon("collections", "t5-qua", "t5-gifts");
        var tag = await CreateTaxon("tags", "t5-the");
        var client = Client(Curator);
        var version = await TaxonVersion("collections", id);

        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/collections/{id}", new { sortOrder = 0, translations = Texts("t5-the"), version }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await client.PutAsJsonAsync($"/admin/tags/{id}", new { sortOrder = 0, translations = Texts("t5-z"), version }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NoContent, (await client.PutAsJsonAsync($"/admin/collections/{id}", new { sortOrder = 0, translations = Texts("t5-qua-moi", "t5-gifts"), version }, Ct)).StatusCode);
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM taxon_slug_history WHERE taxon_id = '{id}' AND locale = 'vi' AND slug = 't5-qua'"));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM audit_log WHERE action = 'TaxonUpdated' AND aggregate_id = '{id}'"));

        var en = (await Client().GetFromJsonAsync<TaxonView[]>("/collections?locale=en", Ct))!.Single(v => v.Id == id);
        Assert.Equal(("en", "t5-gifts", "EN"), (en.Locale, en.Slug, en.Description));
        var tagEn = (await Client().GetFromJsonAsync<TaxonView[]>("/tags?locale=en", Ct))!.Single(v => v.Id == tag);
        Assert.Equal(("vi", "t5-the"), (tagEn.Locale, tagEn.Slug));
        Assert.DoesNotContain((await Client().GetFromJsonAsync<TaxonView[]>("/tags", Ct))!, v => v.Id == id);

        Assert.Equal(HttpStatusCode.NoContent, (await client.DeleteAsync($"/admin/tags/{tag}?version={await TaxonVersion("tags", tag)}", Ct)).StatusCode);
        Assert.DoesNotContain((await Client().GetFromJsonAsync<TaxonView[]>("/tags", Ct))!, v => v.Id == tag);
    }

    // ---- Nhóm sản phẩm và bộ thuộc tính (#486) ----

    static readonly string AttributeManager = Token(CatalogPermissions.AttributeManage);

    static object Lamp(string code, bool variant = false) => new
    {
        code,
        sortOrder = 0,
        names = new[] { new { locale = "vi", label = "Đèn" }, new { locale = "en", label = "Lamp" } },
        attributes = new object[]
        {
            new
            {
                code = "power-source", dataType = "select", required = true, variant,
                labels = new[] { new { locale = "vi", label = "Nguồn điện" } },
                values = new[]
                {
                    new { code = "usb", labels = new[] { new { locale = "vi", label = "USB" } } },
                    new { code = "battery", labels = new[] { new { locale = "vi", label = "Pin" }, new { locale = "en", label = "Battery" } } },
                },
            },
            new { code = "wattage", dataType = "number", unit = "W", required = false, variant = false, labels = new[] { new { locale = "vi", label = "Công suất" } }, values = Array.Empty<object>() },
        },
    };

    async Task<ProductTypeAdminRow> ProductType(Guid id) =>
        (await Client(AttributeManager).GetFromJsonAsync<ProductTypeAdminRow[]>("/admin/product-types", Ct))!.Single(r => r.Id == id);

    [Fact(DisplayName = "Nhóm sản phẩm: tạo bộ thuộc tính (kiểu, đơn vị, giá trị cho phép, bắt buộc, tạo biến thể) có nhãn dịch; mã trùng 409; biến thể không phải select 400; sửa giữ Id theo mã; xóa mềm")]
    public async Task product_type_attribute_set()
    {
        var client = Client(AttributeManager);
        var created = await client.PostAsJsonAsync("/admin/product-types", Lamp("p1-lamp", variant: true), Ct);
        Assert.Equal(HttpStatusCode.OK, created.StatusCode);
        var id = await created.Content.ReadFromJsonAsync<Guid>(Ct);

        var row = await ProductType(id);
        Assert.Equal(["power-source", "wattage"], row.Attributes.Select(a => a.Code));
        var power = row.Attributes[0];
        Assert.Equal(("select", true, true), (power.DataType, power.Required, power.Variant));
        Assert.Equal(["usb", "battery"], power.Values.Select(v => v.Code));
        Assert.Equal("Battery", power.Values[1].Labels.Single(l => l.Locale == "en").Label);
        Assert.Equal(("W", false), (row.Attributes[1].Unit, row.Attributes[1].Variant));

        Assert.Equal(HttpStatusCode.Conflict, (await Client(AttributeManager).PostAsJsonAsync("/admin/product-types", Lamp("p1-lamp"), Ct)).StatusCode);
        var badVariant = new { code = "p1-pot", sortOrder = 0, names = new[] { new { locale = "vi", label = "Chậu" } },
            attributes = new[] { new { code = "height", dataType = "number", required = false, variant = true, labels = new[] { new { locale = "vi", label = "Cao" } }, values = Array.Empty<object>() } } };
        Assert.Equal(HttpStatusCode.BadRequest, (await Client(AttributeManager).PostAsJsonAsync("/admin/product-types", badVariant, Ct)).StatusCode);

        // Sửa: bỏ wattage, thêm drainage, đổi thứ tự giá trị — power-source và usb giữ Id.
        var update = new
        {
            sortOrder = 1,
            names = new[] { new { locale = "vi", label = "Đèn trang trí" } },
            attributes = new object[]
            {
                new { code = "drainage", dataType = "boolean", required = true, variant = false, labels = new[] { new { locale = "vi", label = "Thoát nước" } }, values = Array.Empty<object>() },
                new
                {
                    code = "power-source", dataType = "select", required = false, variant = true,
                    labels = new[] { new { locale = "vi", label = "Nguồn" } },
                    values = new[] { new { code = "solar", labels = new[] { new { locale = "vi", label = "Mặt trời" } } }, new { code = "usb", labels = new[] { new { locale = "vi", label = "USB" } } } },
                },
            },
            version = row.Version,
        };
        Assert.Equal(HttpStatusCode.NoContent, (await client.PutAsJsonAsync($"/admin/product-types/{id}", update, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/product-types/{id}", update, Ct)).StatusCode);
        var after = await ProductType(id);
        Assert.Equal(["drainage", "power-source"], after.Attributes.Select(a => a.Code));
        Assert.Equal(power.Id, after.Attributes[1].Id);
        Assert.Equal(["solar", "usb"], after.Attributes[1].Values.Select(v => v.Code));
        Assert.Equal(power.Values[0].Id, after.Attributes[1].Values[1].Id);
        Assert.Equal(0L, await Scalar($"SELECT count(*) FROM attribute_value_translation t JOIN attribute_value v ON v.id = t.attribute_value_id WHERE v.code = 'battery' AND v.attribute_id = '{power.Id}'"));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM audit_log WHERE action = 'ProductTypeUpdated' AND aggregate_id = '{id}'"));
        Assert.Equal(HttpStatusCode.NotFound, (await client.PutAsJsonAsync($"/admin/product-types/{Guid.CreateVersion7()}", update, Ct)).StatusCode);

        Assert.Equal(HttpStatusCode.NoContent, (await client.DeleteAsync($"/admin/product-types/{id}?version={after.Version}", Ct)).StatusCode);
        Assert.True((await ProductType(id)).Archived);
    }

    [Fact(DisplayName = "ac236_4: thiếu quyền catalog.attribute.manage 403 cho mọi thao tác ghi nhóm sản phẩm và danh sách quản trị; 401 khi chưa đăng nhập")]
    public async Task ac236_4_product_type_writes_require_permission()
    {
        var created = await Client(AttributeManager).PostAsJsonAsync("/admin/product-types", Lamp("p4-lamp"), Ct);
        var id = await created.Content.ReadFromJsonAsync<Guid>(Ct);
        var other = Curator; // có catalog.collection.manage nhưng không có catalog.attribute.manage
        Assert.Equal(HttpStatusCode.Unauthorized, (await Client().PostAsJsonAsync("/admin/product-types", Lamp("p4-x"), Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PostAsJsonAsync("/admin/product-types", Lamp("p4-x"), Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PutAsJsonAsync($"/admin/product-types/{id}",
            new { sortOrder = 0, names = new[] { new { locale = "vi", label = "X" } }, attributes = Array.Empty<object>(), version = 0 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).DeleteAsync($"/admin/product-types/{id}?version=0", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).GetAsync("/admin/product-types", Ct)).StatusCode);
        Assert.Equal(0L, await Scalar("SELECT count(*) FROM product_type WHERE code = 'p4-x'"));
        Assert.Equal(2L, await Scalar($"SELECT count(*) FROM attribute WHERE product_type_id = '{id}'"));
    }

    // ---- Sản phẩm (#487) ----

    static readonly string Editor = Token(CatalogPermissions.ProductManage);

    async Task<Guid> NewProductType(string code)
    {
        var response = await Client(AttributeManager).PostAsJsonAsync("/admin/product-types", Lamp(code), Ct);
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        return await response.Content.ReadFromJsonAsync<Guid>(Ct);
    }

    static object ProductBody(Guid productTypeId, Guid categoryId, string slug, object[]? attributes = null, long? version = null) => new
    {
        productTypeId,
        categoryId,
        translations = new object[]
        {
            new { locale = "vi", name = "Đèn ngủ", slug, seoTitle = "Đèn ngủ gốm" },
            new { locale = "en", name = "Night lamp", description = "EN", slug = slug + "-en" },
        },
        attributes = attributes ?? [new { code = "power-source", values = new[] { "usb" } }, new { code = "wattage", values = new[] { "5.50" } }],
        version,
    };

    async Task<Guid> NewProduct(string slug, Guid? productTypeId = null)
    {
        var type = productTypeId ?? await NewProductType(slug + "-type");
        var response = await Client(Editor).PostAsJsonAsync("/admin/products", ProductBody(type, await Create(slug + "-cat"), slug), Ct);
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        return await response.Content.ReadFromJsonAsync<Guid>(Ct);
    }

    async Task<ProductAdminDetail> Product(Guid id) => (await Client(Editor).GetFromJsonAsync<ProductAdminDetail>($"/admin/products/{id}", Ct))!;

    [Fact(DisplayName = "Sản phẩm nháp: tạo trong nhóm + danh mục với bản dịch/SEO và giá trị thuộc tính chuẩn hoá; slug trùng 409; giá trị sai 400; nhóm/danh mục không có 404; sửa đổi slug lưu lịch sử, sai version 409")]
    public async Task product_draft_create_update()
    {
        var type = await NewProductType("s1-lamp");
        var category = await Create("s1-cat");
        var id = await NewProduct("s1-den", type);

        var p = await Product(id);
        Assert.Equal(("draft", type), (p.Status, p.ProductTypeId));
        Assert.Equal(("Đèn ngủ gốm", "s1-den"), (p.Translations.Single(t => t.Locale == "vi").SeoTitle, p.Translations.Single(t => t.Locale == "vi").Slug));
        Assert.Equal([("power-source", "usb"), ("wattage", "5.5")], p.Attributes.Select(a => (a.Code, Assert.Single(a.Values))));

        var client = Client(Editor);
        Assert.Equal(HttpStatusCode.Conflict, (await Client(Editor).PostAsJsonAsync("/admin/products", ProductBody(type, category, "s1-den"), Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Client(Editor).PostAsJsonAsync("/admin/products",
            ProductBody(type, category, "s1-x", [new { code = "power-source", values = new[] { "solar" } }]), Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await Client(Editor).PostAsJsonAsync("/admin/products", ProductBody(Guid.CreateVersion7(), category, "s1-y"), Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await Client(Editor).PostAsJsonAsync("/admin/products", ProductBody(type, Guid.CreateVersion7(), "s1-z"), Ct)).StatusCode);

        var update = ProductBody(type, category, "s1-den-moi", [new { code = "rooms", values = Array.Empty<string>() }], p.Version);
        Assert.Equal(HttpStatusCode.BadRequest, (await client.PutAsJsonAsync($"/admin/products/{id}", update, Ct)).StatusCode);
        update = ProductBody(type, category, "s1-den-moi", [new { code = "wattage", values = new[] { "7" } }], p.Version);
        Assert.Equal(HttpStatusCode.NoContent, (await client.PutAsJsonAsync($"/admin/products/{id}", update, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/products/{id}", update, Ct)).StatusCode);
        var after = await Product(id);
        Assert.Equal((category, "7"), (after.CategoryId, Assert.Single(after.Attributes).Values.Single()));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM product_slug_history WHERE product_id = '{id}' AND locale = 'vi' AND slug = 's1-den'"));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM audit_log WHERE action = 'ProductUpdated' AND aggregate_id = '{id}'"));
        Assert.Equal(HttpStatusCode.NotFound, (await client.GetAsync($"/admin/products/{Guid.CreateVersion7()}", Ct)).StatusCode);
    }

    [Fact(DisplayName = "Nhóm sản phẩm: không bỏ thuộc tính hoặc giá trị cho phép đang được sản phẩm dùng (409); bỏ cái chưa dùng được")]
    public async Task product_type_blocks_attribute_in_use()
    {
        var type = await NewProductType("s2-lamp");
        await NewProduct("s2-den", type);
        var row = await ProductType(type);
        object Body(object[] attributes) => new { sortOrder = 0, names = new[] { new { locale = "vi", label = "Đèn" } }, attributes, version = row.Version };
        object Power(params string[] codes) => new
        {
            code = "power-source", dataType = "select", required = true, variant = false, labels = new[] { new { locale = "vi", label = "Nguồn" } },
            values = codes.Select(c => new { code = c, labels = new[] { new { locale = "vi", label = c } } }).ToArray(),
        };
        object wattage = new { code = "wattage", dataType = "number", unit = "W", required = false, variant = false, labels = new[] { new { locale = "vi", label = "W" } }, values = Array.Empty<object>() };

        var client = Client(AttributeManager);
        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/product-types/{type}", Body([Power("usb", "battery")]), Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/product-types/{type}", Body([Power("battery"), wattage]), Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NoContent, (await client.PutAsJsonAsync($"/admin/product-types/{type}", Body([Power("usb"), wattage]), Ct)).StatusCode);
    }

    [Fact(DisplayName = "235.9: tạo nhóm sản phẩm gửi lặp cùng Idempotency-Key trả cùng Id, không tạo thêm")]
    public async Task product_type_create_is_idempotent()
    {
        var client = Client(AttributeManager);
        var first = await (await client.PostAsJsonAsync("/admin/product-types", Lamp("s3-lamp"), Ct)).Content.ReadFromJsonAsync<Guid>(Ct);
        var again = await client.PostAsJsonAsync("/admin/product-types", Lamp("s3-lamp"), Ct);
        Assert.Equal((HttpStatusCode.OK, first), (again.StatusCode, await again.Content.ReadFromJsonAsync<Guid>(Ct)));
        Assert.Equal(1L, await Scalar("SELECT count(*) FROM product_type WHERE code = 's3-lamp'"));
    }

    [Fact(DisplayName = "ac236_4: thiếu quyền catalog.product.manage 403 khi tạo/sửa/xem sản phẩm quản trị; 401 khi chưa đăng nhập")]
    public async Task ac236_4_product_writes_require_permission()
    {
        var id = await NewProduct("s4-den");
        var p = await Product(id);
        var other = AttributeManager;
        var body = ProductBody(p.ProductTypeId, p.CategoryId, "s4-x", version: p.Version);
        Assert.Equal(HttpStatusCode.Unauthorized, (await Client().PostAsJsonAsync("/admin/products", body, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PostAsJsonAsync("/admin/products", body, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).PutAsJsonAsync($"/admin/products/{id}", body, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(other).GetAsync($"/admin/products/{id}", Ct)).StatusCode);
        Assert.Equal(0L, await Scalar("SELECT count(*) FROM product_translation WHERE slug = 's4-x'"));
    }

    // ---- Biến thể (#488) ----

    async Task<Guid> VariantProduct(string prefix)
    {
        var typeResponse = await Client(AttributeManager).PostAsJsonAsync("/admin/product-types", Lamp(prefix + "-type", variant: true), Ct);
        var type = await typeResponse.Content.ReadFromJsonAsync<Guid>(Ct);
        var response = await Client(Editor).PostAsJsonAsync("/admin/products",
            ProductBody(type, await Create(prefix + "-cat"), prefix, [new { code = "wattage", values = new[] { "5" } }]), Ct);
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        return await response.Content.ReadFromJsonAsync<Guid>(Ct);
    }

    static object VariantData(string trackingMode = "sku", string? supplyMethod = "stock_only") =>
        new { trackingMode, supplyMethod, weightGrams = 250, lengthMm = 100, widthMm = 100, heightMm = 200, images = new[] { "lamp/1.webp" } };

    async Task<HttpResponseMessage> AddVariant(Guid product, string sku, string power, string trackingMode = "sku", string? token = null,
        string? supplyMethod = "stock_only") =>
        await Client(token ?? Editor).PostAsJsonAsync($"/admin/products/{product}/variants", new
        {
            sku,
            options = new[] { new { code = "power-source", value = power } },
            data = VariantData(trackingMode, supplyMethod),
            version = (await Product(product)).Version,
        }, Ct);

    [Fact(DisplayName = "ac237_1: SKU duy nhất toàn hệ thống — tạo trùng ở sản phẩm khác (khác hoa thường) bị 409, SKU sai dạng 400, không ghi thêm")]
    public async Task ac237_1_sku_unique_system_wide()
    {
        var (a, b) = (await VariantProduct("v1-a"), await VariantProduct("v1-b"));
        Assert.Equal(HttpStatusCode.OK, (await AddVariant(a, "V1-LAMP-USB", "usb")).StatusCode);
        Assert.Equal(HttpStatusCode.Conflict, (await AddVariant(b, "v1-lamp-usb", "usb")).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await AddVariant(b, "V1 LAMP", "usb")).StatusCode);
        Assert.Equal(1L, await Scalar("SELECT count(*) FROM product_variant WHERE sku LIKE 'V1%'"));
        Assert.Equal("V1-LAMP-USB", Assert.Single((await Product(a)).Variants).Sku);
    }

    [Fact(DisplayName = "ac237_2: chỉ tổ hợp được chọn thành biến thể (1 trong 2 giá trị, không sinh tự động); tổ hợp lặp 409, giá trị ngoài danh sách 400")]
    public async Task ac237_2_only_chosen_combination()
    {
        var product = await VariantProduct("v2");
        Assert.Equal(HttpStatusCode.OK, (await AddVariant(product, "V2-USB", "usb")).StatusCode);
        var variant = Assert.Single((await Product(product)).Variants);
        Assert.Equal([("power-source", "usb")], variant.Options.Select(o => (o.Code, o.Value)));
        Assert.Equal(HttpStatusCode.Conflict, (await AddVariant(product, "V2-USB-2", "usb")).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await AddVariant(product, "V2-SOLAR", "solar")).StatusCode);
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM product_variant WHERE product_id = '{product}'"));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM audit_log WHERE action = 'ProductVariantChanged' AND aggregate_id = '{product}'"));
    }

    [Fact(DisplayName = "ac237_3: vô hiệu biến thể lưu active=false và phát catalog.VariantChanged.v1 (active=false, khớp JSON Schema) cho giỏ/shop; kích hoạt lại được")]
    public async Task ac237_3_deactivated_variant_published()
    {
        const string queue = "catalog-variant-changed-capture";
        var factory = new RabbitMQ.Client.ConnectionFactory { Uri = new Uri(_mq.GetConnectionString()) };
        await using var conn = await factory.CreateConnectionAsync(Ct);
        await using var channel = await conn.CreateChannelAsync(cancellationToken: Ct);
        await channel.ExchangeDeclareAsync(CatalogMessaging.VariantChangedExchange, "fanout", durable: true, autoDelete: false, cancellationToken: Ct);
        await channel.QueueDeclareAsync(queue, durable: true, exclusive: false, autoDelete: false, cancellationToken: Ct);
        await channel.QueueBindAsync(queue, CatalogMessaging.VariantChangedExchange, "", cancellationToken: Ct);

        var product = await VariantProduct("v3");
        var id = await (await AddVariant(product, "V3-USB", "usb")).Content.ReadFromJsonAsync<Guid>(Ct);
        var p = await Product(product);
        var client = Client(Editor);
        Assert.Equal(HttpStatusCode.NoContent, (await client.PutAsJsonAsync($"/admin/products/{product}/variants/{id}/active", new { active = false, p.Version }, Ct)).StatusCode);
        Assert.False(Assert.Single((await Product(product)).Variants).Active);
        Assert.Equal(HttpStatusCode.NotFound, (await client.PutAsJsonAsync($"/admin/products/{product}/variants/{Guid.CreateVersion7()}/active",
            new { active = false, (await Product(product)).Version }, Ct)).StatusCode);

        var messages = new List<JsonElement>();
        for (var until = DateTime.UtcNow.AddSeconds(15); messages.Count < 2 && DateTime.UtcNow < until; await Task.Delay(100, Ct))
            if (await channel.BasicGetAsync(queue, autoAck: true, Ct) is { } msg)
            {
                var json = System.Text.Encoding.UTF8.GetString(msg.Body.Span);
                var result = VariantSchema.Evaluate(JsonDocument.Parse(json).RootElement);
                Assert.True(result.IsValid, json);
                messages.Add(JsonDocument.Parse(json).RootElement.Clone());
            }
        Assert.Equal([true, false], messages.Select(m => m.GetProperty("active").GetBoolean()));
        Assert.Equal(("V3-USB", id), (messages[1].GetProperty("sku").GetString(), messages[1].GetProperty("variantId").GetGuid()));

        Assert.Equal(HttpStatusCode.NoContent, (await client.PutAsJsonAsync($"/admin/products/{product}/variants/{id}/active",
            new { active = true, (await Product(product)).Version }, Ct)).StatusCode);
        Assert.True(Assert.Single((await Product(product)).Variants).Active);
    }

    static readonly Json.Schema.JsonSchema VariantSchema = LoadSchema("catalog.VariantChanged.v1.json");

    static Json.Schema.JsonSchema LoadSchema(string name)
    {
        for (var dir = new DirectoryInfo(AppContext.BaseDirectory); dir is not null; dir = dir.Parent)
            if (File.Exists(Path.Combine(dir.FullName, "contracts", "events", name)))
                return Json.Schema.JsonSchema.FromFile(Path.Combine(dir.FullName, "contracts", "events", name));
        throw new FileNotFoundException(name);
    }

    [Fact(DisplayName = "Schema catalog.VariantChanged.v1 chặn message lệch: thiếu trường, SKU chữ thường, chế độ theo dõi lạ, thêm trường lạ")]
    public void variant_schema_rejects_drift()
    {
        bool Valid(string json) => VariantSchema.Evaluate(JsonDocument.Parse(json).RootElement).IsValid;
        const string id = "0193a6f0-0000-7000-8000-000000000001";
        Assert.True(Valid($$"""{"variantId":"{{id}}","productId":"{{id}}","sku":"A-1","trackingMode":"lot","active":true,"weightGrams":null}"""));
        Assert.False(Valid($$"""{"variantId":"{{id}}","productId":"{{id}}","sku":"A-1","active":true}"""));
        Assert.False(Valid($$"""{"variantId":"{{id}}","productId":"{{id}}","sku":"a-1","trackingMode":"lot","active":true}"""));
        Assert.False(Valid($$"""{"variantId":"{{id}}","productId":"{{id}}","sku":"A-1","trackingMode":"batch","active":true}"""));
        Assert.False(Valid($$"""{"variantId":"{{id}}","productId":"{{id}}","sku":"A-1","trackingMode":"lot","active":true,"price":1}"""));
    }

    [Fact(DisplayName = "ac237_4: biến thể lưu chế độ theo dõi sku/lot/serial (đọc lại đúng, sửa được); chế độ khác 400; dữ liệu riêng lưu khối lượng/kích thước/ảnh")]
    public async Task ac237_4_tracking_mode_stored()
    {
        var product = await VariantProduct("v4");
        var id = await (await AddVariant(product, "V4-USB", "usb", "serial")).Content.ReadFromJsonAsync<Guid>(Ct);
        var variant = Assert.Single((await Product(product)).Variants);
        Assert.Equal(("serial", 250, 200), (variant.Data.TrackingMode, variant.Data.WeightGrams, variant.Data.HeightMm));
        Assert.Equal(["lamp/1.webp"], variant.Data.Images);
        Assert.Equal(HttpStatusCode.BadRequest, (await AddVariant(product, "V4-BAT", "battery", "batch")).StatusCode);

        var client = Client(Editor);
        var update = new { data = VariantData("lot"), (await Product(product)).Version };
        Assert.Equal(HttpStatusCode.NoContent, (await client.PutAsJsonAsync($"/admin/products/{product}/variants/{id}", update, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/products/{product}/variants/{id}", update, Ct)).StatusCode);
        Assert.Equal("lot", Assert.Single((await Product(product)).Variants).Data.TrackingMode);
        Assert.Equal("lot", await Text($"SELECT tracking_mode FROM product_variant WHERE id = '{id}'"));
    }

    [Fact(DisplayName = "Nhóm sản phẩm: không bỏ giá trị hoặc tắt cờ tạo biến thể của thuộc tính đang được biến thể dùng (409); sản phẩm có biến thể không đổi nhóm (409)")]
    public async Task variant_locks_attribute_and_type()
    {
        var product = await VariantProduct("v5");
        Assert.Equal(HttpStatusCode.OK, (await AddVariant(product, "V5-USB", "usb")).StatusCode);
        var p = await Product(product);
        var row = await ProductType(p.ProductTypeId);
        object Body(bool variant, params string[] codes) => new
        {
            sortOrder = 0, names = new[] { new { locale = "vi", label = "Đèn" } }, version = row.Version,
            attributes = new object[]
            {
                new
                {
                    code = "power-source", dataType = "select", required = true, variant, labels = new[] { new { locale = "vi", label = "Nguồn" } },
                    values = codes.Select(c => new { code = c, labels = new[] { new { locale = "vi", label = c } } }).ToArray(),
                },
                new { code = "wattage", dataType = "number", unit = "W", required = false, variant = false, labels = new[] { new { locale = "vi", label = "W" } }, values = Array.Empty<object>() },
            },
        };
        var client = Client(AttributeManager);
        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/product-types/{p.ProductTypeId}", Body(true, "battery"), Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Conflict, (await client.PutAsJsonAsync($"/admin/product-types/{p.ProductTypeId}", Body(false, "usb"), Ct)).StatusCode);

        var otherType = await NewProductType("v5-other");
        Assert.Equal(HttpStatusCode.Conflict, (await Client(Editor).PutAsJsonAsync($"/admin/products/{product}",
            ProductBody(otherType, p.CategoryId, "v5", version: p.Version), Ct)).StatusCode);
    }

    [Fact(DisplayName = "ac236_4: thiếu quyền catalog.product.manage 403 khi tạo/sửa/vô hiệu biến thể; 401 khi chưa đăng nhập")]
    public async Task variant_writes_require_permission()
    {
        var product = await VariantProduct("v6");
        var id = await (await AddVariant(product, "V6-USB", "usb")).Content.ReadFromJsonAsync<Guid>(Ct);
        Assert.Equal(HttpStatusCode.Forbidden, (await AddVariant(product, "V6-BAT", "battery", token: AttributeManager)).StatusCode);
        Assert.Equal(HttpStatusCode.Unauthorized, (await Client().PostAsJsonAsync($"/admin/products/{product}/variants", new { sku = "V6-X" }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(AttributeManager).PutAsJsonAsync($"/admin/products/{product}/variants/{id}",
            new { data = VariantData(), version = 0 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(AttributeManager).PutAsJsonAsync($"/admin/products/{product}/variants/{id}/active",
            new { active = false, version = 0 }, Ct)).StatusCode);
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM product_variant WHERE product_id = '{product}' AND active"));
    }

    // ---- Mã vạch/QR (#489) ----

    static (int Width, int Height, (int X, int Y, int W)[] Rects) ParseSvg(string svg)
    {
        var box = System.Text.RegularExpressions.Regex.Match(svg, "viewBox=\"0 0 (\\d+) (\\d+)\"");
        var rects = System.Text.RegularExpressions.Regex.Matches(svg, "<rect x=\"(\\d+)\" y=\"(\\d+)\" width=\"(\\d+)\"")
            .Select(m => (int.Parse(m.Groups[1].Value), int.Parse(m.Groups[2].Value), int.Parse(m.Groups[3].Value))).ToArray();
        return (int.Parse(box.Groups[1].Value), int.Parse(box.Groups[2].Value), rects);
    }

    // Giải mã bằng ZXing (độc lập với bộ sinh): Code128 từ một hàng module, QR từ ma trận module (bỏ vùng trống 4).
    static string DecodeCode128(string svg)
    {
        var (width, _, rects) = ParseSvg(svg);
        var row = new ZXing.Common.BitArray(width);
        foreach (var (x, _, w) in rects)
            for (var i = x; i < x + w; i++)
                row[i] = true;
        return new ZXing.OneD.Code128Reader().decodeRow(0, row, null).Text;
    }

    static string DecodeQr(string svg)
    {
        var (size, _, rects) = ParseSvg(svg);
        var bits = new ZXing.Common.BitMatrix(size - 8);
        foreach (var (x, y, w) in rects)
            for (var i = x; i < x + w; i++)
                bits[i - 4, y - 4] = true;
        return new ZXing.QrCode.Internal.Decoder().decode(bits, null).Text;
    }

    [Fact(DisplayName = "ac237_5: mã vạch Code128 và QR (SVG) sinh từ SKU giải mã lại đúng SKU, kể cả SKU 64 ký tự; loại sai 400, biến thể không có 404, thiếu quyền 403")]
    public async Task ac237_5_barcode_and_qr_from_sku()
    {
        var product = await VariantProduct("b1");
        var longSku = "B1." + new string('X', 59) + "_9";
        var shortId = await (await AddVariant(product, "b1-usb", "usb")).Content.ReadFromJsonAsync<Guid>(Ct);
        var longId = await (await AddVariant(product, longSku, "battery")).Content.ReadFromJsonAsync<Guid>(Ct);
        var client = Client(Editor);
        foreach (var (id, sku) in new[] { (shortId, "B1-USB"), (longId, longSku) })
        {
            var code128 = await client.GetAsync($"/admin/products/{product}/variants/{id}/barcode?kind=code128", Ct);
            Assert.Equal("image/svg+xml", code128.Content.Headers.ContentType?.MediaType);
            Assert.Equal(sku, DecodeCode128(await code128.Content.ReadAsStringAsync(Ct)));
            Assert.Equal(sku, DecodeQr(await client.GetStringAsync($"/admin/products/{product}/variants/{id}/barcode?kind=qr", Ct)));
        }
        Assert.Equal(HttpStatusCode.BadRequest, (await client.GetAsync($"/admin/products/{product}/variants/{shortId}/barcode?kind=ean13", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await client.GetAsync($"/admin/products/{product}/variants/{Guid.CreateVersion7()}/barcode?kind=qr", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await client.GetAsync($"/admin/products/{Guid.CreateVersion7()}/variants/{shortId}/barcode?kind=qr", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(AttributeManager).GetAsync($"/admin/products/{product}/variants/{shortId}/barcode?kind=qr", Ct)).StatusCode);
    }

    // ---- Phương thức cung cấp (#490) ----

    sealed record SupplyView(string SupplyMethod, int Available, int FromStock, int ToMake, int Unavailable, string[] Labels);

    async Task<SupplyView> GetSupply(Guid variant, int quantity) =>
        (await Client().GetFromJsonAsync<SupplyView>($"/variants/{variant}/supply?quantity={quantity}", Ct))!;

    [Fact(DisplayName = "ac238_1: biến thể bắt buộc có phương thức cung cấp — thiếu hoặc sai 400, không ghi; lưu và đọc lại đúng phương thức")]
    public async Task ac238_1_variant_requires_supply_method()
    {
        var product = await VariantProduct("m1");
        Assert.Equal(HttpStatusCode.BadRequest, (await AddVariant(product, "M1-USB", "usb", supplyMethod: null)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await AddVariant(product, "M1-USB", "usb", supplyMethod: "preorder")).StatusCode);
        Assert.Equal(0L, await Scalar($"SELECT count(*) FROM product_variant WHERE product_id = '{product}'"));
        Assert.Equal(HttpStatusCode.OK, (await AddVariant(product, "M1-USB", "usb", supplyMethod: "made_to_order")).StatusCode);
        Assert.Equal("made_to_order", Assert.Single((await Product(product)).Variants).Data.SupplyMethod);
    }

    [Fact(DisplayName = "ac238_2: stock_then_make tách số lượng có sẵn và cần in theo tồn khả dụng hiện tại (mặc định 0 khi chưa có tồn); biến thể vô hiệu 404")]
    public async Task ac238_2_split_available_and_to_make()
    {
        var product = await VariantProduct("m2");
        var id = await (await AddVariant(product, "M2-USB", "usb", supplyMethod: "stock_then_make")).Content.ReadFromJsonAsync<Guid>(Ct);
        Assert.Equal(HttpStatusCode.NotFound, (await Client().GetAsync($"/variants/{id}/supply", Ct)).StatusCode); // sản phẩm nháp không công khai
        await Publish(product);
        var none = await GetSupply(id, 5);
        Assert.Equal(("stock_then_make", 0, 0, 5, 0), (none.SupplyMethod, none.Available, none.FromStock, none.ToMake, none.Unavailable));
        Assert.Equal(["made_to_order"], none.Labels);

        await Scalar($"WITH x AS (INSERT INTO available_stock (variant_id, available, updated_at) VALUES ('{id}', 3, now()) RETURNING 1) SELECT count(*) FROM x");
        var split = await GetSupply(id, 5);
        Assert.Equal((3, 3, 2, 0), (split.Available, split.FromStock, split.ToMake, split.Unavailable));
        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync($"/variants/{id}/supply?quantity=0", Ct)).StatusCode);

        Assert.Equal(HttpStatusCode.NoContent, (await Client(Editor).PutAsJsonAsync($"/admin/products/{product}/variants/{id}/active",
            new { active = false, (await Product(product)).Version }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await Client().GetAsync($"/variants/{id}/supply", Ct)).StatusCode);
    }

    [Fact(DisplayName = "ac238_3: shop (không đăng nhập) nhận nhãn đúng theo phương thức — có sẵn / cần in / hết hàng")]
    public async Task ac238_3_labels_follow_method()
    {
        var product = await VariantProduct("m3");
        var stockOnly = await (await AddVariant(product, "M3-USB", "usb", supplyMethod: "stock_only")).Content.ReadFromJsonAsync<Guid>(Ct);
        var madeToOrder = await (await AddVariant(product, "M3-BAT", "battery", supplyMethod: "made_to_order")).Content.ReadFromJsonAsync<Guid>(Ct);
        await Publish(product);
        Assert.Equal(["out_of_stock"], (await GetSupply(stockOnly, 1)).Labels);
        Assert.Equal(["made_to_order"], (await GetSupply(madeToOrder, 1)).Labels);
        await Scalar($"WITH x AS (INSERT INTO available_stock (variant_id, available, updated_at) VALUES ('{stockOnly}', 2, now()) RETURNING 1) SELECT count(*) FROM x");
        var supply = await GetSupply(stockOnly, 3);
        Assert.Equal(["in_stock"], supply.Labels);
        Assert.Equal((2, 1), (supply.FromStock, supply.Unavailable));
    }

    // ---- Giá bán (#491) ----

    static readonly string Pricer = Token(CatalogPermissions.PriceWrite);

    sealed record PriceView(Guid VariantId, long Price);

    sealed record PriceHistoryRow(long Price, string ChangedBy, DateTimeOffset ChangedAt);

    async Task<HttpStatusCode> SetPrice(Guid product, Guid variant, long price, string? token = null) =>
        (await Client(token ?? Pricer).PutAsJsonAsync($"/admin/products/{product}/variants/{variant}/price",
            new { price, (await Product(product)).Version }, Ct)).StatusCode;

    [Fact(DisplayName = "ac241_1: giá bán bigint VND theo biến thể, cần quyền catalog.price.write; lịch sử ghi giá/ai/lúc nào; order/shop đọc giá hiện hành")]
    public async Task ac241_1_variant_price_with_history()
    {
        var product = await VariantProduct("p1");
        var usb = await (await AddVariant(product, "P1-USB", "usb")).Content.ReadFromJsonAsync<Guid>(Ct);
        var battery = await (await AddVariant(product, "P1-BAT", "battery")).Content.ReadFromJsonAsync<Guid>(Ct);

        Assert.Equal(HttpStatusCode.Forbidden, await SetPrice(product, usb, 150_000, Editor));
        Assert.Equal(HttpStatusCode.BadRequest, await SetPrice(product, usb, 0));
        Assert.Equal(HttpStatusCode.NoContent, await SetPrice(product, usb, 150_000));
        Assert.Equal(HttpStatusCode.NoContent, await SetPrice(product, usb, 3_000_000_000));
        Assert.Equal("bigint", await Text("SELECT data_type::text FROM information_schema.columns WHERE table_name = 'product_variant' AND column_name = 'price'"));

        var history = (await Client(Pricer).GetFromJsonAsync<PriceHistoryRow[]>($"/admin/products/{product}/variants/{usb}/prices", Ct))!;
        Assert.Equal([(3_000_000_000L, "staff-1"), (150_000L, "staff-1")], history.Select(h => (h.Price, h.ChangedBy)));
        Assert.True(history[0].ChangedAt >= history[1].ChangedAt);
        Assert.Equal(3_000_000_000L, Assert.Single((await Product(product)).Variants, v => v.Id == usb).Price);

        // Công khai cho order/shop: chỉ biến thể đang hoạt động đã có giá.
        Assert.Empty((await Client().GetFromJsonAsync<PriceView[]>($"/variants/prices?ids={usb}", Ct))!); // sản phẩm nháp không công khai
        await Publish(product);
        var prices = (await Client().GetFromJsonAsync<PriceView[]>($"/variants/prices?ids={usb}&ids={battery}", Ct))!;
        Assert.Equal([new PriceView(usb, 3_000_000_000)], prices);
        Assert.Equal(HttpStatusCode.NoContent, (await Client(Editor).PutAsJsonAsync($"/admin/products/{product}/variants/{usb}/active",
            new { active = false, (await Product(product)).Version }, Ct)).StatusCode);
        Assert.Empty((await Client().GetFromJsonAsync<PriceView[]>($"/variants/prices?ids={usb}", Ct))!);
        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync("/variants/prices", Ct)).StatusCode);
    }

    sealed record CostView(long Material, long Machine, long Labor, long Parts, long PostProcessing, long Waste, long Packaging, long Total);

    [Fact(DisplayName = "ac241_2: cập nhật cấu phần chi phí (quyền catalog.price.write) không đổi giá bán; chi phí chỉ đọc ở API quản trị")]
    public async Task ac241_2_cost_independent_of_price()
    {
        var product = await VariantProduct("c1");
        var usb = await (await AddVariant(product, "C1-USB", "usb")).Content.ReadFromJsonAsync<Guid>(Ct);
        Assert.Equal(HttpStatusCode.NoContent, await SetPrice(product, usb, 200_000));
        var url = $"/admin/products/{product}/variants/{usb}/cost";
        async Task<HttpStatusCode> PutCost(string token, long material) => (await Client(token).PutAsJsonAsync(url, new
        {
            material, machine = 20_000, labor = 15_000, parts = 5_000, postProcessing = 4_000, waste = 3_000, packaging = 2_000,
            (await Product(product)).Version,
        }, Ct)).StatusCode;
        Assert.Equal(HttpStatusCode.Forbidden, await PutCost(Editor, 30_000));
        Assert.Equal(HttpStatusCode.BadRequest, await PutCost(Pricer, -1));
        Assert.Equal(HttpStatusCode.NoContent, await PutCost(Pricer, 30_000));
        Assert.Equal(HttpStatusCode.NoContent, await PutCost(Pricer, 90_000));

        var cost = (await Client(Pricer).GetFromJsonAsync<CostView>(url, Ct))!;
        Assert.Equal((90_000L, 139_000L), (cost.Material, cost.Total));
        await Publish(product);
        Assert.Equal([new PriceView(usb, 200_000)], (await Client().GetFromJsonAsync<PriceView[]>($"/variants/prices?ids={usb}", Ct))!);
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM product_variant_price WHERE variant_id = '{usb}'"));
        Assert.Equal(HttpStatusCode.Unauthorized, (await Client().GetAsync(url, Ct)).StatusCode);
    }

    // ---- Xuất bản (#500) ----

    static readonly string Submitter = Token(CatalogPermissions.ProductManage, CatalogPermissions.ProductSubmit, CatalogPermissions.ProductApprove);
    static readonly string Reviewer = TokenFor("staff-2", CatalogPermissions.ProductManage, CatalogPermissions.ProductApprove);

    sealed record StatusChangeRow(string FromStatus, string ToStatus, string Actor, string? Reason, DateTimeOffset ChangedAt);

    async Task<HttpStatusCode> Submit(Guid product, string? token = null) =>
        (await Client(token ?? Submitter).PostAsJsonAsync($"/admin/products/{product}/submit", new { (await Product(product)).Version }, Ct)).StatusCode;

    async Task<HttpStatusCode> Review(Guid product, string action, string? reason = null, string? token = null) =>
        (await Client(token ?? Reviewer).PostAsJsonAsync($"/admin/products/{product}/review", new { action, reason, (await Product(product)).Version }, Ct)).StatusCode;

    // Bổ sung đủ biến thể + giá + media để sản phẩm qua kiểm gửi duyệt (#501).
    async Task<Guid> Ready(Guid product, string sku)
    {
        var variant = await (await Client(Editor).PostAsJsonAsync($"/admin/products/{product}/variants",
            new { sku, options = Array.Empty<object>(), data = VariantData(), version = (await Product(product)).Version }, Ct)).Content.ReadFromJsonAsync<Guid>(Ct);
        Assert.Equal(HttpStatusCode.NoContent, await SetPrice(product, variant, 100_000));
        Assert.Equal(HttpStatusCode.NoContent, (await Client(Editor).PutAsJsonAsync($"/admin/products/{product}/media",
            new { media = new[] { new { mediaId = Guid.CreateVersion7(), alt = new[] { new { locale = "vi", text = "Ảnh" } } } }, version = 0 }, Ct)).StatusCode);
        return variant;
    }

    [Fact(DisplayName = "ac239_2: gửi duyệt thiếu biến thể, giá, media bị 409 kèm danh sách mã thiếu; bổ sung đủ thì gửi được")]
    public async Task ac239_2_submit_lists_gaps()
    {
        var product = await NewProduct("gaps-1");
        var response = await Client(Submitter).PostAsJsonAsync($"/admin/products/{product}/submit", new { (await Product(product)).Version }, Ct);
        Assert.Equal(HttpStatusCode.Conflict, response.StatusCode);
        var problem = (await response.Content.ReadFromJsonAsync<JsonElement>(Ct));
        Assert.Equal("Product.SubmissionIncomplete", problem.GetProperty("code").GetString());
        Assert.Equal(["variant_missing", "media_missing"], problem.GetProperty("details").EnumerateArray().Select(d => d.GetString()));
        Assert.Equal("draft", (await Product(product)).Status);
        await Ready(product, "GAPS-1");
        Assert.Equal(HttpStatusCode.NoContent, await Submit(product));
    }

    record BatchItem(Guid ProductId, bool Succeeded, string? Code, string? Message, string[]? Details);

    [Fact(DisplayName = "ac239_3: duyệt hàng loạt trả kết quả từng sản phẩm; sản phẩm lỗi (sai luồng, thiếu dữ liệu, sai phiên bản) không rollback các sản phẩm khác; lô sai 400, thiếu quyền 403")]
    public async Task ac239_3_batch_review_reports_each_product()
    {
        var (a, b, bad, stale, empty) = (await NewProduct("batch-a"), await NewProduct("batch-b"), await NewProduct("batch-c"), await NewProduct("batch-d"), await NewProduct("batch-e"));
        foreach (var (p, sku) in new[] { (a, "BATCH-A"), (b, "BATCH-B"), (stale, "BATCH-D") })
        {
            await Ready(p, sku);
            Assert.Equal(HttpStatusCode.NoContent, await Submit(p));
        }
        var items = new[] { a, bad, b, stale, empty }.Select(async id => new { productId = id, version = (await Product(id)).Version });
        var body = new { action = "approve", reason = (string?)null, items = await Task.WhenAll(items) };
        body.items[3] = new { productId = stale, version = body.items[3].version + 7 };

        var response = await Client(Reviewer).PostAsJsonAsync("/admin/products/review-batch", body, Ct);
        Assert.Equal(HttpStatusCode.OK, response.StatusCode);
        var results = (await response.Content.ReadFromJsonAsync<BatchItem[]>(Ct))!;
        Assert.Equal([a, bad, b, stale, empty], results.Select(r => r.ProductId));
        Assert.Equal([true, false, true, false, false], results.Select(r => r.Succeeded));
        Assert.Equal("Product.TransitionInvalid", results[1].Code);
        Assert.Equal("Concurrency.VersionConflict", results[3].Code);
        Assert.Equal(["published", "draft", "published", "in_review", "draft"], new[] { a, bad, b, stale, empty }.Select(id => Product(id).GetAwaiter().GetResult().Status));
        Assert.Equal(2L, await Scalar($"SELECT count(*) FROM product_status_history WHERE to_status = 'published' AND product_id IN ('{a}', '{b}', '{bad}', '{stale}', '{empty}')"));

        Assert.Equal(HttpStatusCode.BadRequest, (await Client(Reviewer).PostAsJsonAsync("/admin/products/review-batch", new { action = "approve", items = new[] { body.items[0], body.items[0] } }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Client(Reviewer).PostAsJsonAsync("/admin/products/review-batch", new { action = "publish", items = new[] { body.items[0] } }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(Editor).PostAsJsonAsync("/admin/products/review-batch", body, Ct)).StatusCode);
    }

    record RevisionBody(string Status, long Version, JsonElement[] Prices, JsonElement? Safety);

    [Fact(DisplayName = "ac239_4: sửa giá/thông tin an toàn của bản published tạo bản sửa nháp; bản đang bán giữ nguyên tới khi duyệt; có query khác biệt; người gửi không tự duyệt")]
    public async Task ac239_4_published_edit_creates_revision()
    {
        var product = await NewProduct("rev-1");
        var variant = await Ready(product, "REV-1");
        await Publish(product);
        Assert.Equal(HttpStatusCode.NotFound, (await Client(Editor).GetAsync($"/admin/products/{product}/revision", Ct)).StatusCode);

        Assert.Equal(HttpStatusCode.NoContent, await SetPrice(product, variant, 250_000));
        Assert.Equal(HttpStatusCode.NoContent, await SetSafety(product, [new { locale = "vi", text = "Chỉ dùng nguồn 5V" }], []));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM product_variant_price WHERE variant_id = '{variant}'"));      // giá cũ còn nguyên, chưa thêm lịch sử
        Assert.Equal(0L, await Scalar($"SELECT count(*) FROM product_usage WHERE product_id = '{product}'"));

        var diff = (await Client(Editor).GetFromJsonAsync<RevisionBody>($"/admin/products/{product}/revision", Ct))!;
        Assert.Equal("draft", diff.Status);
        Assert.Equal((100_000L, 250_000L), (diff.Prices.Single().GetProperty("current").GetInt64(), diff.Prices.Single().GetProperty("proposed").GetInt64()));
        Assert.Equal("Chỉ dùng nguồn 5V", diff.Safety!.Value.GetProperty("proposedUsage")[0].GetProperty("text").GetString());

        var submit = async (string token, long version) => (await Client(token).PostAsJsonAsync($"/admin/products/{product}/revision/submit", new { version }, Ct)).StatusCode;
        var review = async (string token, string action, string? reason, long version) =>
            (await Client(token).PostAsJsonAsync($"/admin/products/{product}/revision/review", new { action, reason, version }, Ct)).StatusCode;
        Assert.Equal(HttpStatusCode.Conflict, await review(Reviewer, "approve", null, diff.Version));      // chưa gửi duyệt
        Assert.Equal(HttpStatusCode.NoContent, await submit(Submitter, diff.Version));
        Assert.Equal(HttpStatusCode.Conflict, await SetPrice(product, variant, 300_000));                    // đang chờ duyệt: không sửa thêm
        var inReview = (await Client(Editor).GetFromJsonAsync<RevisionBody>($"/admin/products/{product}/revision", Ct))!;
        Assert.Equal(HttpStatusCode.Forbidden, await review(Submitter, "approve", null, inReview.Version)); // tự duyệt
        Assert.Equal(HttpStatusCode.BadRequest, await review(Reviewer, "reject", null, inReview.Version));   // thiếu lý do
        Assert.Equal(HttpStatusCode.NoContent, await review(Reviewer, "reject", "Giá thấp quá", inReview.Version));

        var rejected = (await Client(Editor).GetFromJsonAsync<RevisionBody>($"/admin/products/{product}/revision", Ct))!;
        Assert.Equal("rejected", rejected.Status);
        Assert.Equal(HttpStatusCode.NoContent, await submit(Submitter, rejected.Version));
        var again = (await Client(Editor).GetFromJsonAsync<RevisionBody>($"/admin/products/{product}/revision", Ct))!;
        Assert.Equal(HttpStatusCode.NoContent, await review(Reviewer, "approve", null, again.Version));

        Assert.Equal(HttpStatusCode.NotFound, (await Client(Editor).GetAsync($"/admin/products/{product}/revision", Ct)).StatusCode);
        Assert.Equal(2L, await Scalar($"SELECT count(*) FROM product_variant_price WHERE variant_id = '{variant}'"));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM product_usage WHERE product_id = '{product}'"));
        Assert.Equal("published", (await Product(product)).Status);
    }

    [Fact(DisplayName = "ac239_1: chuyển sai luồng 409; chuyển hợp lệ ghi lịch sử (ai, lúc nào, lý do); người gửi không tự duyệt; quyền submit/approve tách riêng")]
    public async Task ac239_1_publishing_state_machine()
    {
        var product = await NewProduct("pub-1");
        await Ready(product, "PUB-1");
        Assert.Equal(HttpStatusCode.Conflict, await Review(product, "approve"));
        Assert.Equal(HttpStatusCode.Forbidden, await Submit(product, Editor));
        Assert.Equal(HttpStatusCode.NoContent, await Submit(product));
        Assert.Equal(HttpStatusCode.Conflict, await Submit(product));
        Assert.Equal(HttpStatusCode.Forbidden, await Review(product, "approve", token: Submitter)); // tự duyệt
        Assert.Equal(HttpStatusCode.Forbidden, await Review(product, "approve", token: Editor));    // thiếu quyền approve
        Assert.Equal(HttpStatusCode.BadRequest, await Review(product, "reject"));                   // thiếu lý do
        Assert.Equal(HttpStatusCode.BadRequest, await Review(product, "publish"));
        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "reject", "Thiếu ảnh"));
        Assert.Equal(HttpStatusCode.NoContent, await Submit(product));
        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "approve"));
        Assert.Equal("published", (await Product(product)).Status);

        var history = (await Client(Editor).GetFromJsonAsync<StatusChangeRow[]>($"/admin/products/{product}/status-history", Ct))!;
        Assert.Equal([("draft", "in_review", "staff-1", (string?)null), ("in_review", "rejected", "staff-2", "Thiếu ảnh"),
            ("rejected", "in_review", "staff-1", null), ("in_review", "published", "staff-2", null)],
            history.Select(h => (h.FromStatus, h.ToStatus, h.Actor, h.Reason)));
        Assert.True(history.Zip(history.Skip(1)).All(x => x.First.ChangedAt <= x.Second.ChangedAt));
    }

    [Fact(DisplayName = "ac244_4: search_document chỉ có biến thể đang hoạt động của sản phẩm published, cập nhật cùng transaction; nháp/paused/archived/biến thể tắt không có; tên chuẩn hoá bỏ dấu + lower")]
    public async Task ac244_4_search_document_follows_publication()
    {
        var product = await NewProduct("srch-1");
        var variant = await Ready(product, "SRCH-1");
        Task<long> Rows() => Scalar($"SELECT count(*) FROM search_document WHERE product_id = '{product}'");
        Assert.Equal(0L, await Rows()); // nháp
        Assert.Equal(HttpStatusCode.NoContent, await Submit(product));
        Assert.Equal(0L, await Rows()); // chờ duyệt
        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "approve"));
        Assert.True(await Rows() >= 1);
        Assert.Equal("SRCH-1", await Text($"SELECT sku FROM search_document WHERE variant_id = '{variant}' AND locale = 'vi'"));
        Assert.Equal("den ngu", await Text($"SELECT name_norm FROM search_document WHERE variant_id = '{variant}' AND locale = 'vi'"));

        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "pause", "kiểm tra"));
        Assert.Equal(0L, await Rows());
        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "resume"));
        Assert.True(await Rows() >= 1);
        Assert.Equal(HttpStatusCode.NoContent, (await Client(Editor).PutAsJsonAsync($"/admin/products/{product}/variants/{variant}/active",
            new { active = false, (await Product(product)).Version }, Ct)).StatusCode);
        Assert.Equal(0L, await Rows());
        Assert.Equal(HttpStatusCode.NoContent, (await Client(Editor).PutAsJsonAsync($"/admin/products/{product}/variants/{variant}/active",
            new { active = true, (await Product(product)).Version }, Ct)).StatusCode);
        Assert.True(await Rows() >= 1);
        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "archive"));
        Assert.Equal(0L, await Rows());
    }

    record SearchHitBody(Guid VariantId, Guid ProductId, string Sku, string Name, string Match, float Score, long? Price);
    record CategoryFacetBody(Guid CategoryId, int Count);
    record AttributeFacetBody(Guid AttributeId, string Value, int Count);
    record FlagsBody(int InStock, int NeedsPrint, int HasFile);
    record FacetsBody(CategoryFacetBody[] Categories, AttributeFacetBody[] Attributes, FlagsBody Flags);
    record SearchResultBody(SearchHitBody[] Hits, FacetsBody Facets);

    async Task<SearchResultBody> SearchFull(string query) => new(
        (await Client().GetFromJsonAsync<SearchHitBody[]>($"/search?{query}", Ct))!,
        (await Client().GetFromJsonAsync<FacetsBody>($"/search/facets?{query}", Ct))!);

    async Task<SearchHitBody[]> Search(string q) => (await SearchFull($"q={Uri.EscapeDataString(q)}&limit=50")).Hits;

    async Task<Guid> PublishedProduct(string slug, string sku)
    {
        var product = await NewProduct(slug);
        await Ready(product, sku);
        Assert.Equal(HttpStatusCode.NoContent, await Submit(product));
        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "approve"));
        return product;
    }

    [Fact(DisplayName = "ac244_1: tìm 'den ngu' (không dấu, hoa/thường) ra sản phẩm 'Đèn ngủ'; nháp không lọt vào kết quả")]
    public async Task ac244_1_search_without_accents()
    {
        var published = await PublishedProduct("srch-a1", "SRCHA-1");
        var draft = await NewProduct("srch-a1d");
        await Ready(draft, "SRCHA-D");
        foreach (var q in new[] { "den ngu", "ĐÈN NGỦ", "Đèn ngủ" })
        {
            var hits = await Search(q);
            Assert.Contains(hits, h => h.ProductId == published && h.Name == "Đèn ngủ");
            Assert.DoesNotContain(hits, h => h.ProductId == draft);
        }
    }

    [Fact(DisplayName = "ac244_2: lỗi gõ một ký tự ('den nggu', 'dn ngu') vẫn ra sản phẩm, đánh dấu gợi ý")]
    public async Task ac244_2_search_tolerates_typo()
    {
        var product = await PublishedProduct("srch-a2", "SRCHA-2");
        var hit = Assert.Single(await Search("den nggu"), h => h.ProductId == product);
        Assert.Equal("suggestion", hit.Match);
        Assert.Contains(await Search("dèn ngu"), h => h.ProductId == product);
        Assert.Empty(await Search("zzzzqqqq"));
    }

    [Fact(DisplayName = "ac244_3: nhập đúng SKU (không phân biệt hoa/thường) trả biến thể đó ở vị trí đầu; EXPLAIN tìm tên dùng GIN trigram")]
    public async Task ac244_3_exact_sku_first_and_gin()
    {
        var product = await PublishedProduct("srch-a3", "SRCHA-3");
        var variant = (await Product(product)).Variants.Single().Id;
        foreach (var q in new[] { "SRCHA-3", "srcha-3" })
        {
            var first = (await Search(q))[0];
            Assert.Equal((variant, "sku"), (first.VariantId, first.Match));
        }

        await using var c = new NpgsqlConnection(Connection);
        await c.OpenAsync(Ct);
        await using var tx = await c.BeginTransactionAsync(Ct);
        await using (var off = new NpgsqlCommand("SET LOCAL enable_seqscan = off", c, tx)) await off.ExecuteNonQueryAsync(Ct);
        var plan = new System.Text.StringBuilder();
        await using (var explain = new NpgsqlCommand("EXPLAIN SELECT 1 FROM search_document WHERE name_norm % 'den ngu'", c, tx))
        await using (var reader = await explain.ExecuteReaderAsync(Ct))
            while (await reader.ReadAsync(Ct)) plan.AppendLine(reader.GetString(0));
        Assert.Contains("search_document_name_trgm", plan.ToString());
    }

    [Fact(DisplayName = "ac244_5: bộ lọc (danh mục, giá, thuộc tính, có sẵn, cần in, có file) và sắp xếp (giá, mới, bán chạy, đánh giá) kết hợp được; facet đếm đúng trên tập đã lọc")]
    public async Task ac244_5_filters_sort_facets()
    {
        var a = await PublishedProduct("srch-f-a", "SRCHF-A"); // 100k, có sẵn 5
        var b = await PublishedProduct("srch-f-b", "SRCHF-B"); // 100k → 300k, làm theo đơn
        var c = await PublishedProduct("srch-f-c", "SRCHF-C"); // 200k, có sẵn rồi mới làm, hết hàng, có file
        var category = Guid.Parse(await Text($"SELECT category_id::text FROM product WHERE id = '{a}'"));
        async Task Exec(string sql) => await Scalar($"WITH x AS ({sql} RETURNING 1) SELECT count(*) FROM x");
        async Task<Guid> VariantOf(Guid p) => (await Product(p)).Variants.Single().Id;
        var (va, vb, vc) = (await VariantOf(a), await VariantOf(b), await VariantOf(c));
        await Exec($"UPDATE product SET category_id = '{category}' WHERE id IN ('{b}', '{c}')");
        await Exec($"UPDATE product_variant SET supply_method = 'stock_only' WHERE id = '{va}'");
        await Exec($"UPDATE product_variant SET supply_method = 'made_to_order', price = 300000 WHERE id = '{vb}'");
        await Exec($"UPDATE product_variant SET supply_method = 'stock_then_make', price = 200000 WHERE id = '{vc}'");
        await Exec($"INSERT INTO available_stock (variant_id, available, updated_at) VALUES ('{va}', 5, now()), ('{vc}', 0, now())");
        await Exec($"INSERT INTO digital_file (id, product_id, variant_id, name, created_at) VALUES ('{Guid.CreateVersion7()}', '{c}', NULL, 'f.stl', now())");
        await Exec($"INSERT INTO product_stats (product_id, sold_count, rating) VALUES ('{b}', 10, 3), ('{c}', 5, 4.5)");
        // search_document dựng lại theo ghi Product; các thay đổi trên không đổi tên/SKU nên không cần dựng lại.
        async Task<Guid[]> Order(string filter)
        {
            var result = await SearchFull($"categoryId={category}&{filter}");
            return [.. result.Hits.Select(h => h.ProductId)];
        }

        Assert.Equal([a, c, b], await Order("sort=price_asc"));
        Assert.Equal([b, c, a], await Order("sort=price_desc"));
        Assert.Equal([c, b, a], await Order("sort=newest"));
        Assert.Equal([b, c, a], await Order("sort=bestseller"));
        Assert.Equal([c, b, a], await Order("sort=rating"));
        Assert.Equal([b, c], await Order("minPrice=150000&sort=price_desc"));
        Assert.Equal([c], await Order("minPrice=150000&maxPrice=250000"));
        Assert.Equal([a], await Order("inStock=true"));
        Assert.Equal([c], await Order("hasFile=true"));
        Assert.Equal([b, c], await Order("needsPrint=true&sort=bestseller"));
        Assert.Equal([c], await Order("needsPrint=true&hasFile=true&minPrice=150000"));

        var all = await SearchFull($"categoryId={category}");
        Assert.Equal([new CategoryFacetBody(category, 3)], all.Facets.Categories);
        Assert.Equal(new FlagsBody(InStock: 1, NeedsPrint: 2, HasFile: 1), all.Facets.Flags);
        var filtered = await SearchFull($"categoryId={category}&minPrice=150000");
        Assert.Equal([new CategoryFacetBody(category, 2)], filtered.Facets.Categories);
        Assert.Equal(new FlagsBody(0, 2, 1), filtered.Facets.Flags);
        Assert.Equal(2, filtered.Hits.Length);

        // Mỗi sản phẩm của test có nhóm riêng nên thuộc tính riêng: mỗi giá trị đếm 1 và lọc ra đúng sản phẩm đó.
        Assert.All(all.Facets.Attributes, f => Assert.Equal(1, f.Count));
        var attr = all.Facets.Attributes.First();
        var byAttribute = await SearchFull($"categoryId={category}&attributeId={attr.AttributeId}&attributeValue={Uri.EscapeDataString(attr.Value)}");
        Assert.Single(byAttribute.Hits);
        Assert.Empty((await SearchFull($"categoryId={category}&attributeId={attr.AttributeId}&attributeValue=khong-co")).Hits);

        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync("/search?sort=lung-tung&q=den", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync("/search", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync($"/search?categoryId={category}&minPrice=5&maxPrice=1", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Client().GetAsync($"/search?categoryId={category}&attributeId={attr.AttributeId}", Ct)).StatusCode);
    }

    [Fact(DisplayName = "ac245_2: với seed demo 5.000 SKU, truy vấn tìm tên và SKU dùng chỉ mục GIN trigram/B-tree, không quét tuần tự search_document")]
    public async Task ac245_2_search_uses_gin_with_5000_sku()
    {
        var dir = new DirectoryInfo(AppContext.BaseDirectory);
        while (dir is not null && !File.Exists(Path.Combine(dir.FullName, "database", "seed", "demo", "10_catalog-search-5000.sql")))
            dir = dir.Parent;
        var seed = await File.ReadAllTextAsync(Path.Combine(dir!.FullName, "database", "seed", "demo", "10_catalog-search-5000.sql"), Ct);

        await using var c = new NpgsqlConnection(Connection);
        await c.OpenAsync(Ct);
        await using var tx = await c.BeginTransactionAsync(Ct); // seed dùng SET LOCAL; hoàn tác để không ảnh hưởng test khác
        await using (var load = new NpgsqlCommand(seed, c, tx)) await load.ExecuteNonQueryAsync(Ct);
        Assert.Equal(5000L, (long)(await new NpgsqlCommand("SELECT count(*) FROM search_document WHERE sku LIKE 'DEMO-%'", c, tx).ExecuteScalarAsync(Ct))!);
        // Ở 5.000 dòng planner tự chọn quét tuần tự (rẻ hơn dưới 1 ms); tắt để kiểm truy vấn dùng được chỉ mục khi bảng lớn lên.
        await using (var off = new NpgsqlCommand("SET LOCAL enable_seqscan = off", c, tx)) await off.ExecuteNonQueryAsync(Ct);

        async Task<string> Explain(string where)
        {
            var plan = new System.Text.StringBuilder();
            await using var cmd = new NpgsqlCommand($"EXPLAIN SELECT 1 FROM search_document d WHERE {where}", c, tx);
            await using var reader = await cmd.ExecuteReaderAsync(Ct);
            while (await reader.ReadAsync(Ct)) plan.AppendLine(reader.GetString(0));
            return plan.ToString();
        }

        // Cùng dạng điều kiện với SearchReadService: SKU chính xác OR tên chứa cụm OR tên gần đúng (toán tử %).
        // locale = 'vi' chỉ là điều kiện lọc phụ (ít chọn lọc) nên không đưa vào để planner chọn theo điều kiện tìm.
        var like = "'%robot gom den mau 0042%'"; var sim = "'robot gom den mau 0042'";
        var byName = await Explain($"d.sku = 'DEMO-00042' OR d.name_norm LIKE {like} OR d.name_norm % {sim}");
        Assert.True(byName.Contains("BitmapOr") && byName.Contains("search_document_name_trgm") && byName.Contains("search_document_sku_idx")
            && !byName.Contains("Seq Scan on search_document"), byName);
        var sku = await Explain("d.sku = 'DEMO-00042'");
        Assert.True(sku.Contains("search_document_sku_idx"), sku);
    }

    // Đưa thẳng sản phẩm sang published (luồng duyệt có test riêng ac239_1).
    Task Publish(Guid product) => Scalar($"WITH x AS (UPDATE product SET status = 'published' WHERE id = '{product}' RETURNING 1) SELECT count(*) FROM x");

    async Task<string> Text(string sql)
    {
        await using var c = new NpgsqlConnection(Connection);
        await c.OpenAsync(Ct);
        await using var cmd = new NpgsqlCommand(sql, c);
        return (string)(await cmd.ExecuteScalarAsync(Ct))!;
    }

    async Task<long> Scalar(string sql)
    {
        await using var c = new NpgsqlConnection(Connection);
        await c.OpenAsync(Ct);
        await using var cmd = new NpgsqlCommand(sql, c);
        return (long)(await cmd.ExecuteScalarAsync(Ct))!;
    }

    // ---- Upload file in (#494) ----

    record UploadTicketBody(Guid Id, Uri Url, string ContentType, DateTimeOffset ExpiresAt);

    record UploadBody(Guid Id, string FileName, string Status, string? RejectReason, string? Sha256);

    static byte[] Stl(string header)
    {
        var bytes = new byte[84 + 50 * 2];
        System.Text.Encoding.ASCII.GetBytes(header).CopyTo(bytes, 0);
        BitConverter.GetBytes(2u).CopyTo(bytes, 80);
        return bytes;
    }

    [Fact(DisplayName = "ac242_1: upload file in qua presigned PUT vào quarantine/, kiểm định dạng + quét (ClamAV giả); chưa đạt thì không có ở key dùng được")]
    public async Task ac242_1_upload_goes_through_quarantine_and_scan()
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
        while ((await raw.PutAsync($"{s3}/{CatalogBuckets.Files}", null, Ct)).StatusCode is not (HttpStatusCode.OK or HttpStatusCode.Conflict) && DateTime.UtcNow < deadline)
            await Task.Delay(500, Ct);
        await using var host = _factory.WithWebHostBuilder(b => b
            .UseSetting("Storage:ServiceUrl", s3).UseSetting("Storage:AccessKey", "test").UseSetting("Storage:SecretKey", "test"));
        var staff = Token(CatalogPermissions.FileManage);
        HttpClient Api()
        {
            var client = host.CreateClient();
            client.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString("N"));
            client.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", staff);
            return client;
        }

        async Task<UploadBody> Upload(byte[] content, string fileName)
        {
            var response = await Api().PostAsJsonAsync("/admin/uploads", new { fileName, contentType = "model/stl", size = content.Length }, Ct);
            Assert.Equal(HttpStatusCode.OK, response.StatusCode);
            var ticket = (await response.Content.ReadFromJsonAsync<UploadTicketBody>(Ct))!;
            Assert.Contains($"/{CatalogBuckets.Files}/quarantine/{ticket.Id}?", ticket.Url.ToString());
            using var body = new ByteArrayContent(content);
            body.Headers.ContentType = new MediaTypeHeaderValue(ticket.ContentType);
            Assert.Equal(HttpStatusCode.OK, (await raw.PutAsync(ticket.Url, body, Ct)).StatusCode);
            Assert.Equal("pending", (await Api().GetFromJsonAsync<UploadBody>($"/admin/uploads/{ticket.Id}", Ct))!.Status);

            Assert.Equal(HttpStatusCode.NoContent, (await Api().PostAsync($"/admin/uploads/{ticket.Id}/complete", null, Ct)).StatusCode);
            var until = DateTime.UtcNow.AddSeconds(30);
            UploadBody state;
            while ((state = (await Api().GetFromJsonAsync<UploadBody>($"/admin/uploads/{ticket.Id}", Ct))!).Status == "scanning" && DateTime.UtcNow < until)
                await Task.Delay(200, Ct);
            return state;
        }

        async Task<HttpStatusCode> Head(string key) => (await raw.SendAsync(new HttpRequestMessage(HttpMethod.Head, $"{s3}/{CatalogBuckets.Files}/{key}"), Ct)).StatusCode;

        var clean = Stl("minibox lamp");
        var ok = await Upload(clean, "den.stl");
        Assert.Equal(("ready", Convert.ToHexStringLower(SHA256.HashData(clean))), (ok.Status, ok.Sha256));
        Assert.Equal(HttpStatusCode.OK, await Head($"files/{ok.Id}"));
        Assert.Equal(HttpStatusCode.NotFound, await Head($"quarantine/{ok.Id}"));

        var infected = await Upload(Stl(@"X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*"), "virus.stl");
        var fake = await Upload("MZ this is an exe"u8.ToArray(), "fake.stl");
        foreach (var (upload, reason) in new[] { (infected, "infected"), (fake, "format_mismatch") })
        {
            Assert.Equal(("rejected", reason, (string?)null), (upload.Status, upload.RejectReason, upload.Sha256));
            Assert.Equal(HttpStatusCode.NotFound, await Head($"files/{upload.Id}"));
            Assert.Equal(HttpStatusCode.NotFound, await Head($"quarantine/{upload.Id}"));
        }
        Assert.Equal(HttpStatusCode.Conflict, (await Api().PostAsync($"/admin/uploads/{fake.Id}/complete", null, Ct)).StatusCode);

        // Loại không phải file in hoặc quá 100 MiB bị từ chối ngay khi xin URL; thiếu quyền 403.
        Assert.Equal(HttpStatusCode.BadRequest, (await Api().PostAsJsonAsync("/admin/uploads", new { fileName = "a.exe", contentType = "application/x-msdownload", size = 10 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Api().PostAsJsonAsync("/admin/uploads", new { fileName = "a.stl", contentType = "model/stl", size = 104857601L }, Ct)).StatusCode);
        var other = host.CreateClient();
        other.DefaultRequestHeaders.Add("Idempotency-Key", "k");
        other.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", Token(CatalogPermissions.ProductManage));
        Assert.Equal(HttpStatusCode.Forbidden, (await other.PostAsJsonAsync("/admin/uploads", new { fileName = "a.stl", contentType = "model/stl", size = 10 }, Ct)).StatusCode);
        Assert.Equal(3L, await Scalar("SELECT count(*) FROM audit_log WHERE action = 'FileUploadCompleted'"));
    }

    // ---- Thông tin sử dụng và cảnh báo an toàn (#493) ----

    record SafetyClaimBody(string Kind, string Statement);

    record SafetyBody(string? Warning, string? Usage, SafetyClaimBody[] Claims);

    async Task<HttpStatusCode> SetTypeSafety(Guid type, bool required, object[] warnings) =>
        (await Client(AttributeManager).PutAsJsonAsync($"/admin/product-types/{type}/safety",
            new { requiresSafetyInfo = required, warnings, version = await Scalar($"SELECT version FROM product_type WHERE id = '{type}'") }, Ct)).StatusCode;

    async Task<HttpStatusCode> SetSafety(Guid product, object[] usage, object[] claims) =>
        (await Client(Editor).PutAsJsonAsync($"/admin/products/{product}/safety", new { usage, claims, (await Product(product)).Version }, Ct)).StatusCode;

    // Upload đã qua luồng #494 (test ac242_1); ở đây chèn thẳng trạng thái cần.
    async Task<Guid> Upload(string purpose, string status)
    {
        var id = Guid.CreateVersion7();
        var (kind, sha, reason) = (purpose == "evidence" ? "pdf" : "stl", status == "ready" ? $"'{new string('a', 64)}'" : "NULL", status == "rejected" ? "'infected'" : "NULL");
        await Scalar($"""
            WITH x AS (INSERT INTO file_upload (id, purpose, file_name, content_type, kind, declared_size, status, reject_reason, sha256, created_by, created_at, updated_at)
            VALUES ('{id}', '{purpose}', 'f', 'x', '{kind}', 10, '{status}', {reason}, {sha}, 'staff-1', now(), now()) RETURNING 1) SELECT count(*) FROM x
            """);
        return id;
    }

    static object Claim(Guid evidence, string kind = "aquatic_safety") =>
        new { kind, evidenceUploadId = evidence, statements = new[] { new { locale = "vi", text = "An toàn cho cá" }, new { locale = "en", text = "Fish safe" } } };

    [Fact(DisplayName = "ac240_1: nhóm đánh dấu bắt buộc thông tin an toàn; sản phẩm thiếu thông tin thì gửi duyệt bị 409, bổ sung rồi gửi được")]
    public async Task ac240_1_required_safety_info_blocks_submit()
    {
        var type = await NewProductType("safe-1-type");
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(Editor).PutAsJsonAsync($"/admin/product-types/{type}/safety",
            new { requiresSafetyInfo = true, warnings = Array.Empty<object>(), version = 0 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NoContent, await SetTypeSafety(type, true, [new { locale = "vi", text = "Chi tiết nhỏ, không cho trẻ dưới 3 tuổi" }]));
        var product = await NewProduct("safe-1", type);
        await Ready(product, "SAFE-1");

        Assert.Equal(HttpStatusCode.Conflict, await Submit(product));
        Assert.Equal("draft", (await Product(product)).Status);
        Assert.Equal(HttpStatusCode.BadRequest, await SetSafety(product, [new { locale = "en", text = "Use 5V only" }], [])); // thiếu bản vi
        Assert.Equal(HttpStatusCode.NoContent, await SetSafety(product, [new { locale = "vi", text = "Chỉ dùng nguồn 5V, không quá 60°C" }], []));
        Assert.Equal(HttpStatusCode.NoContent, await Submit(product));
        Assert.Equal(1L, await Scalar($"SELECT count(*) FROM audit_log WHERE action = 'ProductTypeSafetyChanged' AND aggregate_id = '{type}'"));
    }

    [Fact(DisplayName = "ac240_2: tuyên bố an toàn thủy sinh/vật liệu không lưu được nếu thiếu tệp căn cứ (không có, chưa đạt kiểm, không phải tệp căn cứ)")]
    public async Task ac240_2_claim_requires_evidence()
    {
        var product = await NewProduct("safe-2");
        foreach (var evidence in new[] { Guid.Empty, Guid.CreateVersion7(), await Upload("evidence", "scanning"), await Upload("evidence", "rejected"), await Upload("print_file", "ready") })
            Assert.Equal(HttpStatusCode.BadRequest, await SetSafety(product, [], [Claim(evidence)]));
        Assert.Equal(0L, await Scalar($"SELECT count(*) FROM product_safety_claim WHERE product_id = '{product}'"));

        var ok = await Upload("evidence", "ready");
        Assert.Equal(HttpStatusCode.NoContent, await SetSafety(product, [], [Claim(ok), Claim(ok, "material")]));
        var admin = (await Client(Editor).GetFromJsonAsync<ProductSafetyAdminView>($"/admin/products/{product}/safety", Ct))!;
        Assert.Equal([("aquatic_safety", ok), ("material", ok)], admin.Claims.Select(c => (c.Kind, c.EvidenceUploadId)));
    }

    [Fact(DisplayName = "ac240_3: trang sản phẩm (shop) hiện cảnh báo theo nhóm + thông tin sử dụng + tuyên bố theo locale có fallback; chưa xuất bản thì 404, không lộ tệp căn cứ")]
    public async Task ac240_3_shop_shows_group_warnings()
    {
        var type = await NewProductType("safe-3-type");
        Assert.Equal(HttpStatusCode.NoContent, await SetTypeSafety(type, false,
            [new { locale = "vi", text = "Cảnh báo điện: không dùng khi ẩm ướt" }, new { locale = "en", text = "Electrical warning: keep dry" }]));
        var product = await NewProduct("safe-3", type);
        Assert.Equal(HttpStatusCode.NoContent, await SetSafety(product, [new { locale = "vi", text = "Lau bằng khăn khô" }], [Claim(await Upload("evidence", "ready"))]));

        var anonymous = _factory.CreateClient();
        Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync($"/products/{product}/safety", Ct)).StatusCode);
        await Publish(product);

        var en = (await anonymous.GetFromJsonAsync<SafetyBody>($"/products/{product}/safety?locale=en", Ct))!;
        Assert.Equal(("Electrical warning: keep dry", "Lau bằng khăn khô"), (en.Warning, en.Usage)); // usage chưa có bản en → fallback vi
        Assert.Equal(new SafetyClaimBody("aquatic_safety", "Fish safe"), Assert.Single(en.Claims));
        var vi = (await anonymous.GetFromJsonAsync<SafetyBody>($"/products/{product}/safety", Ct))!;
        Assert.Equal("Cảnh báo điện: không dùng khi ẩm ướt", vi.Warning);
        var raw = await anonymous.GetStringAsync($"/products/{product}/safety?locale=vi", Ct);
        Assert.DoesNotContain("evidence", raw, StringComparison.OrdinalIgnoreCase);
    }

    // ---- File số (#495) ----

    record FileVersionBody(int Number, Guid UploadId, string Sha256);

    record DigitalFileBody(Guid Id, Guid? VariantId, string Name, long Version, FileVersionBody[] Versions);

    async Task<Guid> ReadyPrintUpload(char sha)
    {
        var id = await Upload("print_file", "ready");
        await Scalar($"WITH x AS (UPDATE file_upload SET sha256 = '{new string(sha, 64)}' WHERE id = '{id}' RETURNING 1) SELECT count(*) FROM x");
        return id;
    }

    [Fact(DisplayName = "ac242_2: file số liên kết sản phẩm; mỗi phiên bản có SHA-256, phiên bản mới không ghi đè bản cũ; upload chưa đạt/đã dùng bị từ chối")]
    public async Task ac242_2_digital_file_versions()
    {
        var product = await NewProduct("file-1");
        var files = Client(Token(CatalogPermissions.FileManage));
        var v1 = await ReadyPrintUpload('a');
        Assert.Equal(HttpStatusCode.BadRequest, (await files.PostAsJsonAsync($"/admin/products/{product}/files",
            new { name = "Đèn ngủ", uploadId = await Upload("print_file", "scanning") }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await Client(Token(CatalogPermissions.FileManage)).PostAsJsonAsync($"/admin/products/{product}/files",
            new { name = "Đèn ngủ", uploadId = v1, variantId = Guid.CreateVersion7() }, Ct)).StatusCode);
        var created = await files.PostAsJsonAsync($"/admin/products/{product}/files", new { name = "Đèn ngủ", uploadId = v1 }, Ct);
        Assert.Equal(HttpStatusCode.OK, created.StatusCode);
        var fileId = await created.Content.ReadFromJsonAsync<Guid>(Ct);

        async Task<DigitalFileBody> File() => Assert.Single((await files.GetFromJsonAsync<DigitalFileBody[]>($"/admin/products/{product}/files", Ct))!);
        var before = await File();
        var v2 = await ReadyPrintUpload('b');
        var added = await files.PostAsJsonAsync($"/admin/files/{fileId}/versions", new { uploadId = v2, before.Version }, Ct);
        Assert.Equal(2, await added.Content.ReadFromJsonAsync<int>(Ct));
        Assert.Equal(HttpStatusCode.Conflict, (await files.PostAsJsonAsync($"/admin/files/{fileId}/versions", new { uploadId = v1, (await File()).Version }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Conflict, (await files.PostAsJsonAsync($"/admin/files/{fileId}/versions", new { uploadId = await ReadyPrintUpload('c'), before.Version }, Ct)).StatusCode);

        var after = await File();
        Assert.Equal([new FileVersionBody(1, v1, new string('a', 64)), new FileVersionBody(2, v2, new string('b', 64))], after.Versions);
        Assert.Equal(before.Versions[0], after.Versions[0]);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(Editor).GetAsync($"/admin/products/{product}/files", Ct)).StatusCode);
    }

    record MediaBody(long Version, MediaItemBody[] Media, PreviewBody[] Previews);
    record MediaItemBody(Guid MediaId, Guid? VariantId, TextBody[] Alt);
    record TextBody(string Locale, string Text);
    record PreviewBody(string Bucket, string Key, string Sha256);

    [Fact(DisplayName = "Media sản phẩm: ảnh công khai theo thứ tự + alt theo locale lưu và đọc lại; sai version 409; alt thiếu vi 400; cần quyền ProductManage")]
    public async Task product_media_roundtrip()
    {
        var product = await NewProduct("media-1");
        var editor = Client(Editor);
        var empty = (await editor.GetFromJsonAsync<MediaBody>($"/admin/products/{product}/media", Ct))!;
        Assert.Equal((0L, 0, 0), (empty.Version, empty.Media.Length, empty.Previews.Length));
        var (a, b) = (Guid.CreateVersion7(), Guid.CreateVersion7());
        object Item(Guid id, string vi, string? en = null) => new { mediaId = id, alt = en is null ? new[] { new { locale = "vi", text = vi } } : [new { locale = "vi", text = vi }, new { locale = "en", text = en }] };

        Assert.Equal(HttpStatusCode.NoContent, (await editor.PutAsJsonAsync($"/admin/products/{product}/media", new { media = new[] { Item(a, "Đèn", "Lamp"), Item(b, "Góc nghiêng") }, version = 0 }, Ct)).StatusCode);
        var first = (await editor.GetFromJsonAsync<MediaBody>($"/admin/products/{product}/media", Ct))!;
        Assert.Equal([a, b], first.Media.Select(m => m.MediaId));
        Assert.Equal(["en", "vi"], first.Media[0].Alt.Select(t => t.Locale));

        Assert.Equal(HttpStatusCode.Conflict, (await editor.PutAsJsonAsync($"/admin/products/{product}/media", new { media = new[] { Item(b, "x") }, version = first.Version + 5 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await editor.PutAsJsonAsync($"/admin/products/{product}/media",
            new { media = new[] { new { mediaId = a, alt = new[] { new { locale = "en", text = "Lamp" } } } }, version = first.Version }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NoContent, (await editor.PutAsJsonAsync($"/admin/products/{product}/media", new { media = new[] { Item(b, "Góc nghiêng"), Item(a, "Đèn") }, version = first.Version }, Ct)).StatusCode);
        Assert.Equal([b, a], (await editor.GetFromJsonAsync<MediaBody>($"/admin/products/{product}/media", Ct))!.Media.Select(m => m.MediaId));
        Assert.Equal(HttpStatusCode.NotFound, (await editor.GetAsync($"/admin/products/{Guid.CreateVersion7()}/media", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(Token(CatalogPermissions.FileManage)).GetAsync($"/admin/products/{product}/media", Ct)).StatusCode);
    }

    [Fact(DisplayName = "ac243_3: asset xem trước ở catalog-preview là preview/{sha256}.glb; key/đường dẫn file in bị 400; DB chặn dòng product_preview có sha256 sai dạng")]
    public async Task ac243_3_preview_asset_separate_from_print_file()
    {
        var product = await NewProduct("media-2");
        var editor = Client(Editor);
        var print = await ReadyPrintUpload('c');
        var hash = new string('d', 64);

        foreach (var bad in new[] { $"files/{print}", print.ToString(), new string('c', 64).ToUpperInvariant() })
            Assert.Equal(HttpStatusCode.BadRequest, (await editor.PutAsJsonAsync($"/admin/products/{product}/previews", new { previews = new[] { new { sha256 = bad } }, version = 0 }, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NoContent, (await editor.PutAsJsonAsync($"/admin/products/{product}/previews", new { previews = new[] { new { sha256 = hash } }, version = 0 }, Ct)).StatusCode);

        var media = (await editor.GetFromJsonAsync<MediaBody>($"/admin/products/{product}/media", Ct))!;
        Assert.Equal([new PreviewBody("catalog-preview", $"preview/{hash}.glb", hash)], media.Previews);
        Assert.DoesNotContain(media.Previews, p => p.Key.Contains(print.ToString()) || p.Bucket == "catalog-files");
        Assert.Equal(0L, await Scalar($"SELECT count(*) FROM product_preview WHERE sha256 = '{new string('c', 64)}'"));
        await Assert.ThrowsAnyAsync<Exception>(() => Scalar($"WITH x AS (INSERT INTO product_preview (id, product_id, sha256, position) VALUES ('{Guid.CreateVersion7()}', '{product}', 'files/{print}', 0) RETURNING 1) SELECT count(*) FROM x"));
    }

    [Fact(DisplayName = "ac242_4: bucket catalog-files bật xác thực: không có presigned URL/credential thì không đọc, ghi, liệt kê được; presigned PUT của catalog vẫn dùng được")]
    public async Task ac242_4_catalog_files_not_public()
    {
        // Cấu hình như môi trường thật (seaweedfs_s3.json): identity catalog chỉ có quyền trên bucket catalog-*, không có quyền ẩn danh.
        const string config = """
            {"identities":[{"name":"catalog","credentials":[{"accessKey":"catalog-key","secretKey":"catalog-secret"}],
              "actions":["Admin:catalog-files","Read:catalog-files","Write:catalog-files","List:catalog-files"]}]}
            """;
        await using var seaweed = new DotNet.Testcontainers.Builders.ContainerBuilder("chrislusf/seaweedfs:4.55")
            .WithResourceMapping(System.Text.Encoding.UTF8.GetBytes(config), DotNet.Testcontainers.Builders.FilePath.Of("/etc/minibox/s3.json"))
            .WithCommand("server", "-dir=/data", "-s3", "-s3.port=8333", "-s3.config=/etc/minibox/s3.json")
            .WithPortBinding(8333, true)
            .WithWaitStrategy(DotNet.Testcontainers.Builders.Wait.ForUnixContainer().UntilHttpRequestIsSucceeded(r => r.ForPort(8333).ForPath("/healthz")))
            .Build();
        await seaweed.StartAsync(Ct);
        var s3 = $"http://{seaweed.Hostname}:{seaweed.GetMappedPublicPort(8333)}";
        using (var admin = new Amazon.S3.AmazonS3Client(new Amazon.Runtime.BasicAWSCredentials("catalog-key", "catalog-secret"),
                   new Amazon.S3.AmazonS3Config { ServiceURL = s3, ForcePathStyle = true, AuthenticationRegion = "us-east-1" }))
        {
            var deadline = DateTime.UtcNow.AddSeconds(60);
            while (true)
            {
                try { await admin.PutBucketAsync(CatalogBuckets.Files, Ct); break; }
                catch (Amazon.S3.AmazonS3Exception) when (DateTime.UtcNow < deadline) { await Task.Delay(500, Ct); }
            }
        }
        await using var host = _factory.WithWebHostBuilder(b => b
            .UseSetting("Storage:ServiceUrl", s3).UseSetting("Storage:AccessKey", "catalog-key").UseSetting("Storage:SecretKey", "catalog-secret"));
        var api = host.CreateClient();
        api.DefaultRequestHeaders.Add("Idempotency-Key", Guid.NewGuid().ToString("N"));
        api.DefaultRequestHeaders.Authorization = new AuthenticationHeaderValue("Bearer", Token(CatalogPermissions.FileManage));
        var content = Stl("private print file");
        var ticket = (await (await api.PostAsJsonAsync("/admin/uploads", new { fileName = "den.stl", contentType = "model/stl", size = content.Length }, Ct))
            .Content.ReadFromJsonAsync<UploadTicketBody>(Ct))!;
        using var raw = new HttpClient();
        using (var body = new ByteArrayContent(content))
        {
            body.Headers.ContentType = new MediaTypeHeaderValue(ticket.ContentType);
            Assert.Equal(HttpStatusCode.OK, (await raw.PutAsync(ticket.Url, body, Ct)).StatusCode); // presigned PUT hợp lệ với bucket bật xác thực
        }
        Assert.Equal(HttpStatusCode.NoContent, (await api.PostAsync($"/admin/uploads/{ticket.Id}/complete", null, Ct)).StatusCode);
        var until = DateTime.UtcNow.AddSeconds(30);
        UploadBody state;
        while ((state = (await api.GetFromJsonAsync<UploadBody>($"/admin/uploads/{ticket.Id}", Ct))!).Status == "scanning" && DateTime.UtcNow < until)
            await Task.Delay(200, Ct);
        Assert.Equal("ready", state.Status); // service (credential riêng) đọc/chuyển được

        var key = $"{s3}/{CatalogBuckets.Files}/files/{ticket.Id}";
        Assert.Equal(HttpStatusCode.Forbidden, (await raw.GetAsync(key, Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.Forbidden, (await raw.GetAsync($"{s3}/{CatalogBuckets.Files}?list-type=2", Ct)).StatusCode);
        using (var overwrite = new ByteArrayContent("x"u8.ToArray()))
            Assert.Equal(HttpStatusCode.Forbidden, (await raw.PutAsync(key, overwrite, Ct)).StatusCode);
        // URL đã ký cho quarantine/ không mở được key khác (chữ ký gắn key).
        Assert.Equal(HttpStatusCode.Forbidden, (await raw.GetAsync(ticket.Url.ToString().Replace("/quarantine/", "/files/"), Ct)).StatusCode);
    }

    // ---- Hồ sơ nguồn, quyền, giấy phép bán (#496) ----

    async Task<(Guid File, HttpClient Client)> FileOf(Guid product)
    {
        var client = Client(Token(CatalogPermissions.FileManage));
        var created = await client.PostAsJsonAsync($"/admin/products/{product}/files", new { name = "Mẫu", uploadId = await ReadyPrintUpload('d') }, Ct);
        return (await created.Content.ReadFromJsonAsync<Guid>(Ct), client);
    }

    static object Source(string kind = "licensed", Guid? evidence = null, bool print = true, bool distribute = true, bool grant = false,
        string? attribution = null, bool shareAlike = false) =>
        new { kind, owner = "Tác giả A", sourceUrl = "https://example.com/m/1", license = "CC BY", evidenceUploadId = evidence, scope = "Toàn cầu",
            attribution, printForSale = print, distributeFile = distribute, grantBuyerPrintForSale = grant, shareAlike };

    async Task<HttpStatusCode> SetRights(HttpClient client, Guid product, Guid file, object source, object? license = null)
    {
        var version = (await client.GetFromJsonAsync<DigitalFileBody[]>($"/admin/products/{product}/files", Ct))!.Single(f => f.Id == file).Version;
        return (await client.PutAsJsonAsync($"/admin/files/{file}/rights", new { source, license, version }, Ct)).StatusCode;
    }

    [Fact(DisplayName = "ac242_3: sản phẩm dùng file nguồn bên thứ ba không gửi duyệt được khi thiếu hồ sơ, bằng chứng giấy phép hoặc quyền in để bán")]
    public async Task ac242_3_third_party_file_blocks_publish()
    {
        var product = await NewProduct("rights-1");
        await Ready(product, "RIGHTS-1");
        var (file, client) = await FileOf(product);
        Assert.Equal(HttpStatusCode.Conflict, await Submit(product)); // chưa khai nguồn

        Assert.Equal(HttpStatusCode.NoContent, await SetRights(client, product, file, Source()));
        Assert.Equal(HttpStatusCode.Conflict, await Submit(product)); // thiếu bằng chứng
        var evidence = await Upload("evidence", "ready");
        Assert.Equal(HttpStatusCode.BadRequest, await SetRights(client, product, file, Source(evidence: await Upload("evidence", "scanning"))));
        Assert.Equal(HttpStatusCode.NoContent, await SetRights(client, product, file, Source(evidence: evidence, print: false)));
        Assert.Equal(HttpStatusCode.Conflict, await Submit(product)); // thiếu quyền in để bán

        Assert.Equal(HttpStatusCode.NoContent, await SetRights(client, product, file, Source(evidence: evidence)));
        Assert.Equal(HttpStatusCode.NoContent, await Submit(product));
    }

    record FileRightsBody(Guid Id, long Version, JsonElement? Source, JsonElement? License);

    [Fact(DisplayName = "ac242_5: giấy phép bán kèm file rộng hơn nguồn hoặc hẹp hơn trái phép bị từ chối; hợp lệ thì lưu theo file")]
    public async Task ac242_5_sale_license_checked_against_source()
    {
        var product = await NewProduct("rights-2");
        var (file, client) = await FileOf(product);
        var personal = new { kind = "personal", forbidRedistribution = true, includeAttribution = false };
        var commercial = new { kind = "commercial", forbidRedistribution = true, includeAttribution = true };

        Assert.Equal(HttpStatusCode.BadRequest, await SetRights(client, product, file, Source(distribute: false), personal));
        Assert.Equal(HttpStatusCode.BadRequest, await SetRights(client, product, file, Source(), commercial));
        Assert.Equal(HttpStatusCode.BadRequest, await SetRights(client, product, file, Source(attribution: "Tác giả A"), personal));
        Assert.Equal(HttpStatusCode.BadRequest, await SetRights(client, product, file, Source(shareAlike: true), personal));
        Assert.Equal(HttpStatusCode.NoContent, await SetRights(client, product, file, Source(grant: true, attribution: "Tác giả A"), commercial));

        var saved = Assert.Single((await client.GetFromJsonAsync<FileRightsBody[]>($"/admin/products/{product}/files", Ct))!);
        Assert.Equal("commercial", saved.License!.Value.GetProperty("kind").GetString());
        Assert.True(saved.Source!.Value.GetProperty("grantBuyerPrintForSale").GetBoolean());
        Assert.Equal("Tác giả A", saved.Source!.Value.GetProperty("attribution").GetString());

        // Đổi sang không bán file: giấy phép bán bị gỡ.
        Assert.Equal(HttpStatusCode.NoContent, await SetRights(client, product, file, Source(kind: "own")));
        var own = Assert.Single((await client.GetFromJsonAsync<FileRightsBody[]>($"/admin/products/{product}/files", Ct))!);
        Assert.Null(own.License);
        Assert.Equal(HttpStatusCode.Forbidden, (await Client(Editor).PutAsJsonAsync($"/admin/files/{file}/rights", new { source = Source(), version = own.Version }, Ct)).StatusCode);
    }

    // ---- API công khai (#508) ----

    static string[] Props(JsonElement e) => e.EnumerateObject().Select(p => p.Name).Order(StringComparer.Ordinal).ToArray();

    [Fact(DisplayName = "ac246_1: API công khai trả 404 cho sản phẩm không published kể cả khi biết slug/ID (nháp, chờ duyệt, tạm dừng); published thì 200")]
    public async Task ac246_1_public_api_404_unless_published()
    {
        var product = await NewProduct("pub-1");
        var variant = await Ready(product, "PUB-1");
        var anonymous = Client();
        async Task AllHidden()
        {
            Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync("/products/pub-1", Ct)).StatusCode);
            Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync("/products/pub-1-en?locale=en", Ct)).StatusCode);
            Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync($"/products/{product}/safety", Ct)).StatusCode);
            Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync($"/variants/{variant}/supply", Ct)).StatusCode);
            Assert.Empty((await anonymous.GetFromJsonAsync<PriceView[]>($"/variants/prices?ids={variant}", Ct))!);
        }
        await AllHidden();                                                   // draft
        Assert.Equal(HttpStatusCode.NoContent, await Submit(product));
        await AllHidden();                                                   // in_review
        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "approve"));
        Assert.Equal(HttpStatusCode.OK, (await anonymous.GetAsync("/products/pub-1", Ct)).StatusCode);
        Assert.Equal([new PriceView(variant, 100_000)], (await anonymous.GetFromJsonAsync<PriceView[]>($"/variants/prices?ids={variant}", Ct))!);
        Assert.Equal(HttpStatusCode.NoContent, await Review(product, "pause", "hết hàng"));
        await AllHidden();                                                   // paused
        Assert.Equal(HttpStatusCode.BadRequest, (await anonymous.GetAsync("/products/pub-1?locale=EN!", Ct)).StatusCode);
    }

    [Fact(DisplayName = "ac246_3: chi tiết sản phẩm công khai không chứa key/URL bucket catalog-files (ảnh biến thể, file in)")]
    public async Task ac246_3_public_product_has_no_catalog_files_key()
    {
        var product = await NewProduct("pub-3");
        await Ready(product, "PUB-3");
        await Publish(product);
        var raw = await Client().GetStringAsync("/products/pub-3", Ct);
        Assert.DoesNotContain("lamp/1.webp", raw);                          // khoá ảnh biến thể ở catalog-files (VariantData)
        Assert.DoesNotContain("catalog-files", raw);
        Assert.DoesNotContain("quarantine/", raw);
    }

    [Fact(DisplayName = "ac246_4: chi tiết sản phẩm công khai chỉ có trường hiển thị — không giá vốn, nguồn quyền, ghi chú, trạng thái/version; biến thể vô hiệu bị ẩn; bản dịch theo locale có fallback")]
    public async Task ac246_4_public_product_dto_has_no_internal_data()
    {
        var product = await NewProduct("pub-4");
        var variant = await Ready(product, "PUB-4");
        Assert.Equal(HttpStatusCode.NoContent, (await Client(Pricer).PutAsJsonAsync($"/admin/products/{product}/variants/{variant}/cost", new
        {
            material = 30_000, machine = 20_000, labor = 15_000, parts = 5_000, postProcessing = 4_000, waste = 3_000, packaging = 2_000,
            (await Product(product)).Version,
        }, Ct)).StatusCode);
        await Publish(product);

        var vi = JsonDocument.Parse(await Client().GetStringAsync("/products/pub-4", Ct)).RootElement;
        Assert.Equal(["alternates", "attributes", "categoryId", "description", "id", "locale", "media", "name", "seoDescription", "seoTitle", "slug", "taxonIds", "variants"], Props(vi));
        var v = Assert.Single(vi.GetProperty("variants").EnumerateArray());
        Assert.Equal(["id", "options", "price", "sku"], Props(v));
        Assert.Equal((100_000L, "PUB-4"), (v.GetProperty("price").GetInt64(), v.GetProperty("sku").GetString()));
        Assert.Equal(["alt", "mediaId", "variantId"], Props(Assert.Single(vi.GetProperty("media").EnumerateArray())));
        Assert.Equal(("vi", "Đèn ngủ", "Đèn ngủ gốm"), (vi.GetProperty("locale").GetString(), vi.GetProperty("name").GetString(), vi.GetProperty("seoTitle").GetString()));
        Assert.Equal(["en:pub-4-en", "vi:pub-4"], vi.GetProperty("alternates").EnumerateArray().Select(a => $"{a.GetProperty("locale")}:{a.GetProperty("slug")}"));

        var en = JsonDocument.Parse(await Client().GetStringAsync("/products/pub-4-en?locale=en", Ct)).RootElement;
        Assert.Equal(("en", "Night lamp", "pub-4-en"), (en.GetProperty("locale").GetString(), en.GetProperty("name").GetString(), en.GetProperty("slug").GetString()));
        Assert.Equal("Ảnh", en.GetProperty("media")[0].GetProperty("alt").GetString());          // alt chưa có en → fallback vi
        var raw = await Client().GetStringAsync("/products/pub-4", Ct);
        foreach (var secret in new[] { "material", "cost", "\"status\"", "version", "supplyMethod", "trackingMode", "license", "evidence", "note" })
            Assert.DoesNotContain(secret, raw, StringComparison.OrdinalIgnoreCase);

        await Scalar($"WITH x AS (UPDATE product_variant SET active = false WHERE id = '{variant}' RETURNING 1) SELECT count(*) FROM x");
        Assert.Empty(JsonDocument.Parse(await Client().GetStringAsync("/products/pub-4", Ct)).RootElement.GetProperty("variants").EnumerateArray());
    }

    record SlugRedirectBody(string Locale, string Slug);

    [Fact(DisplayName = "Slug cũ → slug mới: sản phẩm published, danh mục, bộ sưu tập trả slug hiện hành để shop redirect 301; slug hiện hành hoặc không có thì 404; sản phẩm chưa published 404")]
    public async Task slug_redirect_old_to_new()
    {
        var type = await NewProductType("pub-r-type");
        var category = await Create("pub-r-cat");
        var product = await (await Client(Editor).PostAsJsonAsync("/admin/products", ProductBody(type, category, "pub-r"), Ct)).Content.ReadFromJsonAsync<Guid>(Ct);
        Assert.Equal(HttpStatusCode.NoContent, (await Client(Editor).PutAsJsonAsync($"/admin/products/{product}",
            ProductBody(type, category, "pub-r2", version: (await Product(product)).Version), Ct)).StatusCode);
        var anonymous = Client();
        Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync("/slug-redirects/product/pub-r", Ct)).StatusCode); // nháp
        await Publish(product);

        Assert.Equal(new SlugRedirectBody("vi", "pub-r2"), await anonymous.GetFromJsonAsync<SlugRedirectBody>("/slug-redirects/product/pub-r", Ct));
        Assert.Equal(new SlugRedirectBody("en", "pub-r2-en"), await anonymous.GetFromJsonAsync<SlugRedirectBody>("/slug-redirects/product/pub-r-en?locale=en", Ct));
        Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync("/products/pub-r", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync("/slug-redirects/product/pub-r2", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync("/slug-redirects/product/khong-co", Ct)).StatusCode);
        Assert.Equal(HttpStatusCode.BadRequest, (await anonymous.GetAsync("/slug-redirects/bucket/pub-r", Ct)).StatusCode);

        Assert.Equal(HttpStatusCode.NoContent, (await Client(Manager).PutAsJsonAsync($"/admin/categories/{category}",
            new { sortOrder = 0, translations = Texts("pub-r-cat2"), version = (await Admin(category)).Version }, Ct)).StatusCode);
        Assert.Equal(new SlugRedirectBody("vi", "pub-r-cat2"), await anonymous.GetFromJsonAsync<SlugRedirectBody>("/slug-redirects/category/pub-r-cat", Ct));
        await Create("pub-r-cat");                                             // 235.5: slug cũ được danh mục khác dùng lại → ưu tiên slug hiện hành, không redirect
        Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync("/slug-redirects/category/pub-r-cat", Ct)).StatusCode);

        var collection = await CreateTaxon("collections", "pub-r-col");
        Assert.Equal(HttpStatusCode.NoContent, (await Client(Curator).PutAsJsonAsync($"/admin/collections/{collection}",
            new { sortOrder = 0, translations = Texts("pub-r-col2"), version = await TaxonVersion("collections", collection) }, Ct)).StatusCode);
        Assert.Equal(new SlugRedirectBody("vi", "pub-r-col2"), await anonymous.GetFromJsonAsync<SlugRedirectBody>("/slug-redirects/collection/pub-r-col", Ct));
        Assert.Equal(HttpStatusCode.NotFound, (await anonymous.GetAsync("/slug-redirects/tag/pub-r-col", Ct)).StatusCode);
    }
}
