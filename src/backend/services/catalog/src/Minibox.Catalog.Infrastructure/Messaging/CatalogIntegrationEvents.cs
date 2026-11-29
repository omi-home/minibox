using Minibox.BuildingBlocks.Application.Storage;
using Minibox.BuildingBlocks.Domain;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Contracts.Events;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Aggregates.Uploads;

namespace Minibox.Catalog.Infrastructure.Messaging;

/// <summary>Ánh xạ domain event của catalog sang integration event trong <c>Minibox.Catalog.Contracts</c> để phát qua outbox;
/// <see cref="FileUploadCompleted"/> thành lệnh nội bộ <see cref="InspectUpload"/> (queue cục bộ bền).</summary>
public sealed class CatalogIntegrationEvents : IIntegrationEventMapper
{
    /// <inheritdoc/>
    public object? Map(IDomainEvent domainEvent) => domainEvent switch
    {
        ProductVariantChanged e => new VariantChangedV1(e.VariantId, e.ProductId, e.Sku, e.TrackingMode, e.Active, e.WeightGrams, e.LengthMm, e.WidthMm, e.HeightMm),
        FileUploadCompleted e => new InspectUpload(e.UploadId),
        _ => null,
    };
}
