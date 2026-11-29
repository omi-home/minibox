using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.Metadata.Builders;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Domain.Aggregates.Files;

namespace Minibox.Catalog.Infrastructure.Persistence.Configurations;

/// <summary>Mapping <see cref="DigitalFile"/> ↔ <c>digital_file</c>, phiên bản ↔ <c>file_version</c> (chỉ ghi thêm).</summary>
public sealed class DigitalFileConfiguration : IEntityTypeConfiguration<DigitalFile>
{
    /// <inheritdoc/>
    public void Configure(EntityTypeBuilder<DigitalFile> builder)
    {
        builder.IsAggregateRoot();
        builder.ToTable("digital_file");
        builder.Ignore(x => x.Latest);
        builder.OwnsMany(x => x.Versions, v =>
        {
            v.ToTable("file_version");
            v.WithOwner().HasForeignKey("FileId");
            v.HasKey(x => x.Id);
            v.Property(x => x.Id).ValueGeneratedNever();
        });
        builder.Navigation(x => x.Versions).HasField("_versions");
    }
}
