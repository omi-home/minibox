using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.Metadata.Builders;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Domain.Aggregates.Files;

namespace Minibox.Catalog.Infrastructure.Persistence.Configurations;

/// <summary>Mapping <see cref="DigitalFile"/> ↔ <c>digital_file</c>, phiên bản ↔ <c>file_version</c> (chỉ ghi thêm),
/// hồ sơ nguồn ↔ <c>file_source</c>, giấy phép bán ↔ <c>file_sale_license</c>.</summary>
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
        builder.OwnsOne(x => x.Source, s =>
        {
            s.ToTable("file_source");
            s.WithOwner().HasForeignKey("FileId");
            s.Ignore(x => x.ThirdParty);
        });
        builder.OwnsOne(x => x.License, l =>
        {
            l.ToTable("file_sale_license");
            l.WithOwner().HasForeignKey("FileId");
        });
    }
}
