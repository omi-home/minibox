using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.Metadata.Builders;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Infrastructure.Persistence.Configurations;

/// <summary>Mapping <see cref="Product"/> ↔ <c>product</c>, bản dịch ↔ <c>product_translation</c>, lịch sử slug ↔ <c>product_slug_history</c>,
/// lịch sử trạng thái ↔ <c>product_status_history</c>, giá trị thuộc tính ↔ <c>product_attribute_value</c>, bộ sưu tập/thẻ ↔ <c>product_taxon</c>, biến thể ↔ <c>product_variant</c> (+ <c>_option</c>, lịch sử giá <c>_price</c>, chi phí ước tính <c>_cost</c>), thông tin sử dụng ↔ <c>product_usage</c>, tuyên bố an toàn ↔ <c>product_safety_claim</c> (+ <c>_translation</c>).</summary>
public sealed class ProductConfiguration : IEntityTypeConfiguration<Product>
{
    /// <inheritdoc/>
    public void Configure(EntityTypeBuilder<Product> builder)
    {
        builder.IsAggregateRoot();
        builder.ToTable("product");
        builder.Ignore(x => x.TaxonIds);
        builder.OwnsMany(x => x.Translations, t =>
        {
            t.ToTable("product_translation");
            t.WithOwner().HasForeignKey("ProductId");
            t.HasKey("ProductId", nameof(ProductTranslation.Locale));
        });
        builder.Navigation(x => x.Translations).HasField("_translations");
        builder.OwnsMany(x => x.SlugHistory, h =>
        {
            h.ToTable("product_slug_history");
            h.WithOwner().HasForeignKey("ProductId");
            h.HasKey("ProductId", nameof(ProductSlugRedirect.Locale), nameof(ProductSlugRedirect.Slug));
        });
        builder.Navigation(x => x.SlugHistory).HasField("_slugHistory");
        builder.OwnsMany(x => x.AttributeValues, v =>
        {
            v.ToTable("product_attribute_value");
            v.WithOwner().HasForeignKey("ProductId");
            v.HasKey("ProductId", nameof(ProductAttributeValue.AttributeId), nameof(ProductAttributeValue.Value));
        });
        builder.Navigation(x => x.AttributeValues).HasField("_attributeValues");
        builder.OwnsMany(x => x.Taxa, t =>
        {
            t.ToTable("product_taxon");
            t.WithOwner().HasForeignKey("ProductId");
            t.HasKey("ProductId", nameof(ProductTaxonLink.TaxonId));
        });
        builder.Navigation(x => x.Taxa).HasField("_taxa");
        builder.OwnsMany(x => x.Variants, v =>
        {
            v.ToTable("product_variant");
            v.WithOwner().HasForeignKey("ProductId");
            v.HasKey(x => x.Id);
            v.Property(x => x.Id).ValueGeneratedNever();
            v.OwnsMany(x => x.Options, o =>
            {
                o.ToTable("product_variant_option");
                o.WithOwner().HasForeignKey("VariantId");
                o.HasKey("VariantId", nameof(ProductVariantOption.AttributeId));
                // Khoá (FK, Guid) của owned collection mặc định bị coi là sinh khi thêm → dòng mới thành UPDATE; Id do ứng dụng gán.
                o.Property(x => x.AttributeId).ValueGeneratedNever();
            });
            v.Navigation(x => x.Options).HasField("_options");
            v.OwnsMany(x => x.PriceHistory, h =>
            {
                h.ToTable("product_variant_price");
                h.WithOwner().HasForeignKey("VariantId");
                h.HasKey(x => x.Id);
                h.Property(x => x.Id).ValueGeneratedNever();
            });
            v.Navigation(x => x.PriceHistory).HasField("_priceHistory");
            v.OwnsOne(x => x.Cost, c =>
            {
                c.ToTable("product_variant_cost");
                c.WithOwner().HasForeignKey("VariantId");
                c.Ignore(x => x.Total);
            });
        });
        builder.Navigation(x => x.Variants).HasField("_variants");
        builder.OwnsMany(x => x.StatusHistory, h =>
        {
            h.ToTable("product_status_history");
            h.WithOwner().HasForeignKey("ProductId");
            h.HasKey(x => x.Id);
            h.Property(x => x.Id).ValueGeneratedNever();
        });
        builder.Navigation(x => x.StatusHistory).HasField("_statusHistory");
        builder.OwnsMany(x => x.Usage, u =>
        {
            u.ToTable("product_usage");
            u.WithOwner().HasForeignKey("ProductId");
            u.HasKey("ProductId", nameof(ProductUsageText.Locale));
        });
        builder.Navigation(x => x.Usage).HasField("_usage");
        builder.OwnsMany(x => x.SafetyClaims, c =>
        {
            c.ToTable("product_safety_claim");
            c.WithOwner().HasForeignKey("ProductId");
            c.HasKey(x => x.Id);
            c.Property(x => x.Id).ValueGeneratedNever();
            c.OwnsMany(x => x.Statements, s =>
            {
                s.ToTable("product_safety_claim_translation");
                s.WithOwner().HasForeignKey("ClaimId");
                s.HasKey("ClaimId", nameof(ProductSafetyClaimText.Locale));
            });
            c.Navigation(x => x.Statements).HasField("_statements");
        });
        builder.Navigation(x => x.SafetyClaims).HasField("_claims");
    }
}
