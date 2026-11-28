using Minibox.BuildingBlocks.Domain;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Contracts.Events;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Infrastructure.Messaging;

/// <summary>Ánh xạ domain event của catalog sang integration event trong <c>Minibox.Catalog.Contracts</c> để phát qua outbox.</summary>
public sealed class CatalogIntegrationEvents : IIntegrationEventMapper
{
    /// <inheritdoc/>
    public object? Map(IDomainEvent domainEvent) => domainEvent switch
    {
        ProductVariantChanged e => new VariantChangedV1(e.VariantId, e.ProductId, e.Sku, e.TrackingMode, e.Active, e.WeightGrams, e.LengthMm, e.WidthMm, e.HeightMm),
        _ => null,
    };
}
