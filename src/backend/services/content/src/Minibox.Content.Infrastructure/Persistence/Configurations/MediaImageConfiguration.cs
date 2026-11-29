using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.Metadata.Builders;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Content.Domain.Aggregates.Media;

namespace Minibox.Content.Infrastructure.Persistence.Configurations;

/// <summary>Mapping <see cref="MediaImage"/> ↔ <c>media_image</c>, bản công khai ↔ <c>media_rendition</c>.</summary>
public sealed class MediaImageConfiguration : IEntityTypeConfiguration<MediaImage>
{
    /// <inheritdoc/>
    public void Configure(EntityTypeBuilder<MediaImage> builder)
    {
        builder.IsAggregateRoot();
        builder.ToTable("media_image");
        builder.Ignore(x => x.QuarantineKey);
        builder.Ignore(x => x.OriginalKey);
        builder.OwnsMany(x => x.Renditions, r =>
        {
            r.ToTable("media_rendition");
            r.WithOwner().HasForeignKey("MediaId");
            r.HasKey("MediaId", nameof(MediaRendition.Key)); // cùng ảnh tải hai lần cho cùng key (hash nội dung)
        });
        builder.Navigation(x => x.Renditions).HasField("_renditions");
    }
}
