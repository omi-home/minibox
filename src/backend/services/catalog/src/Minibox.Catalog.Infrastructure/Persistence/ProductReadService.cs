using Microsoft.EntityFrameworkCore;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Products;
using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Read service sản phẩm: LINQ <c>AsNoTracking</c> + <c>Select</c> chiếu thẳng ra DTO.</summary>
/// <param name="db">DbContext của request.</param>
public sealed class ProductReadService(CatalogDbContext db) : IProductReadService
{
    /// <inheritdoc/>
    public async Task<ProductAdminDetail?> GetAsync(Guid id, CancellationToken cancellationToken = default)
    {
        var p = await db.Set<Product>().AsNoTracking().AsSplitQuery().Where(x => x.Id == id)
            .Select(x => new
            {
                x.Id, x.ProductTypeId, x.CategoryId, x.Status, x.Version,
                Translations = x.Translations.OrderBy(t => t.Locale)
                    .Select(t => new ProductTranslationDto(t.Locale, t.Name, t.Description, t.Slug, t.SeoTitle, t.SeoDescription)).ToArray(),
                Values = x.AttributeValues.Select(v => new { v.AttributeId, v.Value }).ToArray(),
                TaxonIds = x.Taxa.Select(t => t.TaxonId).ToArray(),
                Variants = x.Variants.OrderBy(v => v.Id).Select(v => new
                {
                    v.Id, v.Sku, v.Active, v.Price,
                    Data = new VariantDataDto(v.TrackingMode, v.WeightGrams, v.LengthMm, v.WidthMm, v.HeightMm, v.Images, v.SupplyMethod),
                    Options = v.Options.Select(o => new { o.AttributeId, o.Value }).ToArray(),
                }).ToArray(),
            })
            .SingleOrDefaultAsync(cancellationToken);
        if (p is null)
            return null;
        // Mã và thứ tự thuộc tính lấy từ nhóm hiện tại của sản phẩm (giá trị chỉ thuộc nhóm này).
        var attributes = await db.Set<ProductType>().AsNoTracking().Where(t => t.Id == p.ProductTypeId).SelectMany(t => t.Attributes)
            .Select(a => new { a.Id, a.Code, a.SortOrder }).ToArrayAsync(cancellationToken);
        var values = attributes.OrderBy(a => a.SortOrder)
            .Select(a => new ProductAttributeDto(a.Code, p.Values.Where(v => v.AttributeId == a.Id).Select(v => v.Value).Order(StringComparer.Ordinal).ToArray()))
            .Where(a => a.Values.Length > 0).ToArray();
        var ordered = attributes.OrderBy(a => a.SortOrder).ToArray();
        var variants = p.Variants.Select(v => new ProductVariantDto(v.Id, v.Sku,
            ordered.SelectMany(a => v.Options.Where(o => o.AttributeId == a.Id).Select(o => new VariantOptionDto(a.Code, o.Value))).ToArray(),
            v.Active, v.Data, v.Price)).ToArray();
        return new ProductAdminDetail(p.Id, p.ProductTypeId, p.CategoryId, p.Status, p.Version, p.Translations, values, p.TaxonIds, variants);
    }

    /// <inheritdoc/>
    public async Task<Guid?> FindPublishedBySlugAsync(string slug, IReadOnlyList<string> locales, CancellationToken cancellationToken = default)
    {
        var hits = await db.Set<Product>().AsNoTracking().Where(p => p.Status == ProductStatuses.Published)
            .SelectMany(p => p.Translations.Where(t => t.Slug == slug && locales.Contains(t.Locale)), (p, t) => new { p.Id, t.Locale })
            .ToArrayAsync(cancellationToken);
        return hits.Length == 0 ? null : hits.MinBy(h => locales.ToList().IndexOf(h.Locale))!.Id;
    }

    /// <inheritdoc/>
    public Task<string?> GetActiveSupplyMethodAsync(Guid variantId, CancellationToken cancellationToken = default) =>
        db.Set<Product>().AsNoTracking().Where(p => p.Status == ProductStatuses.Published).SelectMany(p => p.Variants).Where(v => v.Id == variantId && v.Active)
            .Select(v => v.SupplyMethod).SingleOrDefaultAsync(cancellationToken);

    /// <inheritdoc/>
    public Task<VariantPriceView[]> GetActivePricesAsync(IReadOnlyCollection<Guid> variantIds, CancellationToken cancellationToken = default) =>
        db.Set<Product>().AsNoTracking().Where(p => p.Status == ProductStatuses.Published).SelectMany(p => p.Variants)
            .Where(v => variantIds.Contains(v.Id) && v.Active && v.Price != null)
            .Select(v => new VariantPriceView(v.Id, v.Price!.Value)).ToArrayAsync(cancellationToken);

    /// <inheritdoc/>
    public async Task<VariantPriceHistoryRow[]?> GetPriceHistoryAsync(Guid productId, Guid variantId, CancellationToken cancellationToken = default)
    {
        var variant = await db.Set<Product>().AsNoTracking().Where(p => p.Id == productId).SelectMany(p => p.Variants).Where(v => v.Id == variantId)
            .Select(v => new { History = v.PriceHistory.OrderByDescending(h => h.Id).Select(h => new VariantPriceHistoryRow(h.Price, h.ChangedBy, h.ChangedAt)).ToArray() })
            .SingleOrDefaultAsync(cancellationToken);
        return variant?.History;
    }

    /// <inheritdoc/>
    public async Task<(bool Found, VariantCostView? Cost)> GetCostAsync(Guid productId, Guid variantId, CancellationToken cancellationToken = default)
    {
        var variant = await db.Set<Product>().AsNoTracking().Where(p => p.Id == productId).SelectMany(p => p.Variants).Where(v => v.Id == variantId)
            .Select(v => new { v.Cost }).SingleOrDefaultAsync(cancellationToken);
        return variant is null ? (false, null)
            : (true, variant.Cost is { } c ? new VariantCostView(c.Material, c.Machine, c.Labor, c.Parts, c.PostProcessing, c.Waste, c.Packaging, c.Total) : null);
    }

    /// <inheritdoc/>
    public async Task<ProductStatusChangeRow[]?> GetStatusHistoryAsync(Guid productId, CancellationToken cancellationToken = default)
    {
        var product = await db.Set<Product>().AsNoTracking().Where(p => p.Id == productId)
            .Select(p => new
            {
                History = p.StatusHistory.OrderBy(h => h.Id)
                    .Select(h => new ProductStatusChangeRow(h.FromStatus, h.ToStatus, h.Actor, h.Reason, h.ChangedAt)).ToArray(),
            })
            .SingleOrDefaultAsync(cancellationToken);
        return product?.History;
    }

    /// <inheritdoc/>
    public Task<string?> GetSkuAsync(Guid productId, Guid variantId, CancellationToken cancellationToken = default) =>
        db.Set<Product>().AsNoTracking().Where(p => p.Id == productId).SelectMany(p => p.Variants)
            .Where(v => v.Id == variantId).Select(v => v.Sku).SingleOrDefaultAsync(cancellationToken);
}
