using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.Metadata.Builders;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Infrastructure.Persistence.Configurations;

/// <summary>Mapping <see cref="ProductGallery"/> ↔ <c>product_gallery</c>, ảnh ↔ <c>product_media</c> (alt ↔ <c>product_media_alt</c>),
/// asset xem trước ↔ <c>product_preview</c>.</summary>
public sealed class ProductGalleryConfiguration : IEntityTypeConfiguration<ProductGallery>
{
    /// <inheritdoc/>
    public void Configure(EntityTypeBuilder<ProductGallery> builder)
    {
        builder.IsAggregateRoot();
        builder.ToTable("product_gallery");
        builder.Property(x => x.Id).HasColumnName("product_id");
        builder.OwnsMany(x => x.Items, m =>
        {
            m.ToTable("product_media");
            m.WithOwner().HasForeignKey("ProductId");
            m.HasKey(x => x.Id);
            m.Property(x => x.Id).ValueGeneratedNever();
            m.OwnsMany(x => x.Alt, a =>
            {
                a.ToTable("product_media_alt");
                a.WithOwner().HasForeignKey("MediaRowId");
                a.HasKey("MediaRowId", nameof(ProductMediaAlt.Locale));
            });
            m.Navigation(x => x.Alt).HasField("_alt");
        });
        builder.Navigation(x => x.Items).HasField("_items");
        builder.OwnsMany(x => x.Previews, p =>
        {
            p.ToTable("product_preview");
            p.WithOwner().HasForeignKey("ProductId");
            p.HasKey(x => x.Id);
            p.Property(x => x.Id).ValueGeneratedNever();
            p.Ignore(x => x.Key);
        });
        builder.Navigation(x => x.Previews).HasField("_previews");
    }
}
