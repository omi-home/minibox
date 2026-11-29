using Microsoft.EntityFrameworkCore;
using Minibox.BuildingBlocks.Domain;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Repository <see cref="Product"/>.</summary>
/// <param name="db">DbContext của command.</param>
public sealed class ProductRepository(CatalogDbContext db) : EfRepository<Product, Guid>(db), IProductRepository
{
    /// <inheritdoc/>
    /// <remarks>ponytail: kiểm trước khi ghi như <c>TaxonRepository</c>; hai lệnh song song cùng slug vẫn có thể vỡ unique index (500).</remarks>
    public async Task<bool> AnySlugTakenAsync(Guid productId, IReadOnlyCollection<ProductText> texts, CancellationToken cancellationToken = default)
    {
        var slugs = texts.Select(t => t.Slug).ToArray();
        var taken = await Set.AsNoTracking().Where(p => p.Id != productId).SelectMany(p => p.Translations)
            .Where(t => slugs.Contains(t.Slug)).Select(t => new { t.Locale, t.Slug }).ToListAsync(cancellationToken);
        return taken.Any(t => texts.Any(x => x.Locale == t.Locale && x.Slug == t.Slug));
    }

    /// <inheritdoc/>
    /// <remarks>ponytail: kiểm trước khi ghi; hai lệnh song song cùng SKU ở hai sản phẩm vẫn vỡ unique index <c>product_variant_sku</c> (500, không ghi trùng).</remarks>
    public Task<bool> SkuTakenAsync(Guid variantId, string sku, CancellationToken cancellationToken = default) =>
        Set.AsNoTracking().SelectMany(p => p.Variants).AnyAsync(v => v.Sku == sku && v.Id != variantId, cancellationToken);

    /// <inheritdoc/>
    /// <remarks>Sau khi ghi sản phẩm, dựng lại <c>search_document</c> của nó trên cùng transaction: chỉ biến thể đang hoạt động của sản phẩm
    /// <c>published</c> có dòng (spec §7.2). Lỗi hoặc rollback thì cả hai cùng huỷ.</remarks>
    public override async Task<Result> UpdateAsync(Product aggregate, long expectedVersion, CancellationToken cancellationToken = default)
    {
        var saved = await base.UpdateAsync(aggregate, expectedVersion, cancellationToken);
        if (saved.IsFailure)
            return saved;
        var id = aggregate.Id;
        await Db.Database.ExecuteSqlAsync($"DELETE FROM search_document WHERE product_id = {id}", cancellationToken);
        await Db.Database.ExecuteSqlAsync($"""
            INSERT INTO search_document (variant_id, locale, product_id, sku, name_norm)
            SELECT v.id, t.locale, p.id, v.sku, lower(unaccent(t.name))
            FROM product p
            JOIN product_variant v ON v.product_id = p.id AND v.active
            JOIN product_translation t ON t.product_id = p.id
            WHERE p.id = {id} AND p.status = 'published'
            """, cancellationToken);
        return saved;
    }
}
