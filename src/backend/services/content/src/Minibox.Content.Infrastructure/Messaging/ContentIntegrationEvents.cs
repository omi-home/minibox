using Minibox.BuildingBlocks.Application.Storage;
using Minibox.BuildingBlocks.Domain;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Content.Domain.Aggregates.Media;

namespace Minibox.Content.Infrastructure.Messaging;

/// <summary>Ánh xạ domain event của content sang message phát qua outbox: <see cref="MediaUploadCompleted"/> thành lệnh nội bộ <see cref="InspectUpload"/>
/// (queue cục bộ bền).</summary>
public sealed class ContentIntegrationEvents : IIntegrationEventMapper
{
    /// <inheritdoc/>
    public object? Map(IDomainEvent domainEvent) => domainEvent switch
    {
        MediaUploadCompleted e => new InspectUpload(e.MediaId),
        _ => null,
    };
}
