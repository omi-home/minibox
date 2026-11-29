using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.Metadata.Builders;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Domain.Aggregates.Uploads;

namespace Minibox.Catalog.Infrastructure.Persistence.Configurations;

/// <summary>Mapping <see cref="FileUpload"/> ↔ <c>file_upload</c>.</summary>
public sealed class FileUploadConfiguration : IEntityTypeConfiguration<FileUpload>
{
    /// <inheritdoc/>
    public void Configure(EntityTypeBuilder<FileUpload> builder)
    {
        builder.IsAggregateRoot();
        builder.ToTable("file_upload");
        builder.Ignore(x => x.QuarantineKey);
        builder.Ignore(x => x.ReadyKey);
    }
}
