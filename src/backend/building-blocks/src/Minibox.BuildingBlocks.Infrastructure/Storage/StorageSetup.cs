using Mediator;
using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.DependencyInjection;
using Minibox.BuildingBlocks.Application.Storage;
using Wolverine;
using Wolverine.ErrorHandling;
using Wolverine.Runtime.Handlers;

namespace Minibox.BuildingBlocks.Infrastructure.Storage;

/// <summary>Handler Wolverine của <see cref="InspectUpload"/>: gửi lệnh <see cref="UploadInspectionCommand"/> của service qua Mediator trong scope riêng
/// (transaction, audit do pipeline lo).</summary>
public static class InspectUploadHandler
{
    /// <summary>Lỗi hạ tầng (kho, ClamAV, DB) thử lại ngay vài lần, rồi hẹn giờ thử lại; hết lượt vào dead letter.</summary>
    /// <param name="chain">Chuỗi handler do Wolverine dựng.</param>
    public static void Configure(HandlerChain chain) => chain.OnAnyException()
        .RetryWithCooldown(TimeSpan.FromSeconds(1), TimeSpan.FromSeconds(10), TimeSpan.FromMinutes(1))
        .Then.ScheduleRetry(TimeSpan.FromMinutes(5), TimeSpan.FromMinutes(30), TimeSpan.FromHours(2));

    /// <summary>Gửi lệnh kiểm qua <see cref="ISender"/>.</summary>
    /// <param name="message">Lệnh.</param>
    /// <param name="scopes">Tạo scope DI (ISender đăng ký bằng factory, Wolverine không tự inject).</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Task hoàn tất khi đã ghi kết quả kiểm.</returns>
    /// <exception cref="InvalidOperationException">Handler trả lỗi (vd xung đột phiên bản); Wolverine thử lại.</exception>
    public static async Task Handle(InspectUpload message, IServiceScopeFactory scopes, CancellationToken cancellationToken)
    {
        await using var scope = scopes.CreateAsyncScope();
        var command = scope.ServiceProvider.GetRequiredService<UploadInspectionCommand>().Create(message.UploadId);
        var result = await scope.ServiceProvider.GetRequiredService<ISender>().Send(command, cancellationToken);
        if (result.IsFailure)
            throw new InvalidOperationException($"Kiểm upload {message.UploadId} lỗi: {result.Error.Code}");
    }
}

/// <summary>Đăng ký kho object, bộ quét mã độc và luồng kiểm quarantine (spec §7.1).</summary>
public static class StorageSetup
{
    /// <summary>Queue cục bộ bền nhận <see cref="InspectUpload"/>.</summary>
    public const string InspectQueue = "upload-inspection";

    /// <summary>Đăng ký <see cref="IObjectStorage"/> (S3), <see cref="IMalwareScanner"/> và <see cref="QuarantineInspector"/>.</summary>
    /// <remarks>Cấu hình: <c>Storage:ServiceUrl</c>, <c>Storage:PublicUrl</c> (tuỳ chọn), <c>Storage:AccessKey</c>, <c>Storage:SecretKey</c>
    /// (đọc khi dùng lần đầu, bước sinh OpenAPI không cần); <c>ClamAv:Host</c>, <c>ClamAv:Port</c> (mặc định 3310).
    /// Thiếu <c>ClamAv:Host</c> thì chỉ Development dùng <see cref="FakeMalwareScanner"/>; môi trường khác (staging, production) từ chối khởi động (spec §7.3).</remarks>
    /// <param name="services">DI container.</param>
    /// <param name="configuration">Cấu hình ứng dụng.</param>
    /// <param name="allowFakeScanner">Cho phép bộ quét giả (chỉ Development).</param>
    /// <returns><paramref name="services"/>.</returns>
    /// <exception cref="InvalidOperationException">Thiếu <c>ClamAv:Host</c> khi không cho phép bộ quét giả.</exception>
    public static IServiceCollection AddMiniboxFileStorage(this IServiceCollection services, IConfiguration configuration, bool allowFakeScanner)
    {
        services.AddSingleton<IObjectStorage>(_ => new S3ObjectStorage(new ObjectStorageOptions(
            Required(configuration, "Storage:ServiceUrl"), configuration["Storage:PublicUrl"] is { Length: > 0 } publicUrl ? publicUrl : null,
            Required(configuration, "Storage:AccessKey"), Required(configuration, "Storage:SecretKey"))));
        if (configuration["ClamAv:Host"] is { Length: > 0 } host)
            services.AddSingleton<IMalwareScanner>(new ClamAvScanner(host, configuration.GetValue("ClamAv:Port", 3310)));
        else if (allowFakeScanner)
            services.AddSingleton<IMalwareScanner, FakeMalwareScanner>();
        else
            throw new InvalidOperationException("Thiếu ClamAv:Host; bộ quét giả chỉ dùng ở Development.");
        return services.AddScoped<QuarantineInspector>();
    }

    /// <summary>Định tuyến <see cref="InspectUpload"/> (phát qua outbox) vào queue cục bộ bền <see cref="InspectQueue"/>, xử lý bằng <see cref="InspectUploadHandler"/>.</summary>
    /// <param name="options">Tuỳ chọn Wolverine đã gọi <c>UseMiniboxMessaging</c>.</param>
    /// <returns><paramref name="options"/>.</returns>
    public static WolverineOptions InspectUploadsLocally(this WolverineOptions options)
    {
        options.PublishMessage<InspectUpload>().ToLocalQueue(InspectQueue).UseDurableInbox();
        options.Discovery.IncludeType(typeof(InspectUploadHandler));
        return options;
    }

    static string Required(IConfiguration configuration, string key) =>
        configuration[key] is { Length: > 0 } value ? value : throw new InvalidOperationException($"Thiếu cấu hình {key}");
}
