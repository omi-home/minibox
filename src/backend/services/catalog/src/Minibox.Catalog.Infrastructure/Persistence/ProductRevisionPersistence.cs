using System.Text.Json;
using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.ChangeTracking;
using Microsoft.EntityFrameworkCore.Metadata.Builders;
using Microsoft.EntityFrameworkCore.Storage.ValueConversion;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Mapping <see cref="ProductRevision"/> ↔ <c>product_revision</c>; giá và thông tin an toàn mới lưu cột jsonb.</summary>
public sealed class ProductRevisionConfiguration : IEntityTypeConfiguration<ProductRevision>
{
    /// <inheritdoc/>
    public void Configure(EntityTypeBuilder<ProductRevision> builder)
    {
        builder.IsAggregateRoot();
        builder.ToTable("product_revision");
        builder.Property(x => x.Prices).HasColumnType("jsonb").HasConversion(Json<IReadOnlyList<PriceChange>>(), Comparer<IReadOnlyList<PriceChange>>());
        builder.Property(x => x.Safety).HasColumnType("jsonb").HasConversion(Json<SafetyChange?>(), Comparer<SafetyChange?>());
    }

    static ValueConverter<T, string> Json<T>() =>
        new(v => JsonSerializer.Serialize(v, (JsonSerializerOptions?)null), v => JsonSerializer.Deserialize<T>(v, (JsonSerializerOptions?)null)!);

    static ValueComparer<T> Comparer<T>() => new(
        (a, b) => JsonSerializer.Serialize(a, (JsonSerializerOptions?)null) == JsonSerializer.Serialize(b, (JsonSerializerOptions?)null),
        v => JsonSerializer.Serialize(v, (JsonSerializerOptions?)null).GetHashCode(),
        v => JsonSerializer.Deserialize<T>(JsonSerializer.Serialize(v, (JsonSerializerOptions?)null), (JsonSerializerOptions?)null)!);
}

/// <summary>Repository <see cref="ProductRevision"/>.</summary>
/// <param name="db">DbContext của command.</param>
public sealed class ProductRevisionRepository(CatalogDbContext db) : EfRepository<ProductRevision, Guid>(db), IProductRevisionRepository
{
    /// <inheritdoc/>
    public Task<ProductRevision?> GetOpenAsync(Guid productId, CancellationToken cancellationToken = default) =>
        Set.FirstOrDefaultAsync(r => r.ProductId == productId && r.Status != RevisionStatuses.Applied, cancellationToken);
}

/// <summary>Đọc khác biệt bản sửa ↔ bản đang bán bằng LINQ <c>AsNoTracking</c>.</summary>
/// <param name="db">DbContext.</param>
public sealed class ProductRevisionReadService(CatalogDbContext db) : IProductRevisionReadService
{
    /// <inheritdoc/>
    public async Task<ProductRevisionDiff?> GetOpenDiffAsync(Guid productId, CancellationToken cancellationToken = default)
    {
        var revision = await db.Set<ProductRevision>().AsNoTracking()
            .FirstOrDefaultAsync(r => r.ProductId == productId && r.Status != RevisionStatuses.Applied, cancellationToken);
        if (revision is null)
            return null;
        var live = await db.Set<Product>().AsNoTracking().Where(p => p.Id == productId)
            .Select(p => new
            {
                Variants = p.Variants.Select(v => new { v.Id, v.Sku, v.Price }).ToArray(),
                Usage = p.Usage.Select(u => new LocalizedTextDto(u.Locale, u.Text)).ToArray(),
                Claims = p.SafetyClaims.OrderBy(c => c.SortOrder)
                    .Select(c => new SafetyClaimDto(c.Kind, c.EvidenceUploadId, c.Statements.Select(s => new LocalizedTextDto(s.Locale, s.Statement)).ToArray()))
                    .ToArray(),
            })
            .SingleAsync(cancellationToken);
        var prices = revision.Prices.Select(c => (Change: c, Variant: live.Variants.FirstOrDefault(v => v.Id == c.VariantId)))
            .Where(x => x.Variant is not null).Select(x => new PriceDiff(x.Change.VariantId, x.Variant!.Sku, x.Variant.Price, x.Change.Price)).ToArray();
        var safety = revision.Safety is { } s
            ? new SafetyDiff(live.Usage, [.. s.Usage.Select(u => new LocalizedTextDto(u.Locale, u.Text))], live.Claims,
                [.. s.Claims.Select(c => new SafetyClaimDto(c.Kind, c.EvidenceUploadId, [.. c.Statements.Select(t => new LocalizedTextDto(t.Locale, t.Text))]))])
            : null;
        return new ProductRevisionDiff(revision.Id, revision.Status, revision.CreatedBy, revision.RejectReason, revision.Version, prices, safety);
    }
}
