using Minibox.Catalog.Contracts.Events;
using Wolverine;
using Wolverine.RabbitMQ;

namespace Minibox.Catalog.Infrastructure.Messaging;

/// <summary>Định tuyến integration event của catalog ra RabbitMQ.</summary>
public static class CatalogMessaging
{
    /// <summary>Exchange fanout nhận <c>catalog.VariantChanged.v1</c>; mỗi service cần bản sao biến thể bind một queue bền vào đây.</summary>
    public const string VariantChangedExchange = "catalog.VariantChanged.v1";

    /// <summary>Phát <see cref="VariantChangedV1"/> qua outbox tới exchange fanout <see cref="VariantChangedExchange"/>.</summary>
    /// <param name="options">Tuỳ chọn Wolverine đã gọi <c>UseMiniboxMessaging</c>.</param>
    public static void PublishCatalogEvents(this WolverineOptions options) =>
        options.PublishMessage<VariantChangedV1>().ToRabbitExchange(VariantChangedExchange, e =>
        {
            e.ExchangeType = ExchangeType.Fanout;
            e.IsDurable = true;
        });
}
