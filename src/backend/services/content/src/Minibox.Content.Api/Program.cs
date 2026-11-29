using JasperFx;
using Minibox.BuildingBlocks.Application.Behaviors;
using Minibox.BuildingBlocks.Infrastructure.Messaging;
using Minibox.BuildingBlocks.Infrastructure.Migrations;
using Minibox.BuildingBlocks.Infrastructure.Storage;
using Minibox.BuildingBlocks.Web;
using Minibox.Content.Api.Endpoints.Media;
using Minibox.Content.Application;
using Minibox.Content.Infrastructure;
using Minibox.Content.Infrastructure.Persistence;
using Npgsql;
using Wolverine;

// --migrate: áp migration bằng role content_migrator rồi thoát (spec §4.4). Chuỗi kết nối migrator chỉ lấy từ biến môi trường
// do job deploy cấp từ secret; không đặt trong appsettings, không dùng cho runtime.
if (DbMigrator.RunIfRequested(args, "content", typeof(Program).Assembly,
        () => Environment.GetEnvironmentVariable(Program.MigratorConnectionVariable)
              ?? throw new InvalidOperationException($"Thiếu biến môi trường {Program.MigratorConnectionVariable}")) is int code)
    return code;

// Composition root (spec §5.2): chỉ đăng ký và map; endpoint nằm ở Endpoints/, xử lý ở Application/Features (StructureRules kiểm).
var builder = WebApplication.CreateBuilder(args);
// Staging/production: bí mật đọc từ Docker secret /run/secrets (ConnectionStrings__App, …), không qua biến môi trường.
builder.Configuration.AddMiniboxSecrets();
// Runtime dùng role content_app (chỉ DML): ConnectionStrings__App; RabbitMQ: ConnectionStrings__RabbitMq (amqp://…).
// Lúc build sinh OpenAPI (contracts/openapi) host không có cấu hình: dùng giá trị giữ chỗ, không kết nối.
var appConnection = builder.Configuration.RequiredConnectionString("App", "Host=openapi-build");
var rabbitMq = builder.Configuration.RequiredConnectionString("RabbitMq", "amqp://openapi-build");

// URL nội bộ của identity (trùng iss của access token) để lấy JWKS: Identity__Authority (deploy/apps.yaml).
var identityAuthority = builder.Configuration["Identity:Authority"]
    ?? (MiniboxConfiguration.IsGeneratingOpenApi ? "http://openapi-build" : throw new InvalidOperationException("Thiếu Identity:Authority"));

builder.AddMiniboxObservability("content");
// Wolverine kết nối PostgreSQL/RabbitMQ ngay khi dựng host; bước sinh OpenAPI lúc build chỉ cần metadata endpoint nên bỏ qua.
if (!MiniboxConfiguration.IsGeneratingOpenApi)
    builder.Host.UseWolverine(o =>
    {
        o.UseMiniboxMessaging(appConnection, ContentDbContext.Schema, new Uri(rabbitMq));
        o.InspectUploadsLocally();
        // Handler nghiệp vụ đi qua Mediator; tắt quét quy ước để Wolverine không nhận nhầm *Handler. Consumer khai báo tường minh khi có.
        o.Discovery.DisableConventionalDiscovery();
    });
builder.Services
    .AddMiniboxWeb()
    .AddMiniboxJwtAuthentication(identityAuthority)
    .AddSingleton(_ => NpgsqlDataSource.Create(appConnection))
    // SeaweedFS: Storage__ServiceUrl/PublicUrl/AccessKey/SecretKey; ClamAV: ClamAv__Host (thiếu thì chỉ Development dùng bộ quét giả).
    .AddMiniboxFileStorage(builder.Configuration, builder.Environment.IsDevelopment() || MiniboxConfiguration.IsGeneratingOpenApi)
    .AddContentApplication()
    .AddContentInfrastructure(appConnection)
    .AddMediator(options =>
    {
        options.ServiceLifetime = ServiceLifetime.Scoped;
        // Thứ tự spec §5.4: logging → validation → authorization → transaction (chỉ command) → idempotency (trong transaction).
        options.PipelineBehaviors =
        [
            typeof(LoggingBehavior<,>),
            typeof(ValidationBehavior<,>),
            typeof(AuthorizationBehavior<,>),
            typeof(TransactionBehavior<,>),
            typeof(IdempotencyBehavior<,>),
        ];
    });

var app = builder.Build();
app.UseMiniboxWeb();
app.MapMiniboxHealthChecks();
app.MapMediaEndpoints();
// `codegen write`: sinh code Wolverine lúc build image (TypeLoadMode.Static, src/backend/Dockerfile).
if (args is ["codegen", ..])
    return await app.RunJasperFxCommands(args);
app.Run();
return 0;

/// <summary>Điểm vào của service content: Api, hoặc job migrate khi có cờ <c>--migrate</c>.</summary>
public partial class Program
{
    /// <summary>Biến môi trường chứa chuỗi kết nối role <c>content_migrator</c>, chỉ đọc khi chạy <c>--migrate</c>.</summary>
    public const string MigratorConnectionVariable = "MINIBOX_MIGRATOR_CONNECTION";
}
