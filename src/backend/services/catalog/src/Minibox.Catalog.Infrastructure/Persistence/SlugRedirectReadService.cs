using Microsoft.EntityFrameworkCore;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Categories;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Aggregates.Taxa;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Tra lịch sử slug bằng LINQ <c>AsNoTracking</c>: sản phẩm <c>published</c>, danh mục/taxon chưa lưu trữ.</summary>
/// <param name="db">DbContext của request.</param>
public sealed class SlugRedirectReadService(CatalogDbContext db) : ISlugRedirectReadService
{
    /// <inheritdoc/>
    public async Task<LocaleSlug[]> CurrentSlugsAsync(string kind, string slug, IReadOnlyList<string> locales, CancellationToken cancellationToken = default)
    {
        switch (kind)
        {
            case SlugKinds.Product:
            {
                var live = db.Set<Product>().AsNoTracking().Where(p => p.Status == ProductStatuses.Published);
                if (await live.AnyAsync(p => p.Translations.Any(t => t.Slug == slug && locales.Contains(t.Locale)), cancellationToken))
                    return [];
                var owner = await live.SelectMany(p => p.SlugHistory.Where(h => h.Slug == slug && locales.Contains(h.Locale)), (p, h) => new { p.Id, h.ReplacedAt })
                    .OrderByDescending(x => x.ReplacedAt).Select(x => (Guid?)x.Id).FirstOrDefaultAsync(cancellationToken);
                return owner is null ? [] : await live.Where(p => p.Id == owner)
                    .SelectMany(p => p.Translations.Where(t => locales.Contains(t.Locale)), (_, t) => new LocaleSlug(t.Locale, t.Slug)).ToArrayAsync(cancellationToken);
            }
            case SlugKinds.Category:
            {
                var live = db.Set<Category>().AsNoTracking().Where(c => c.ArchivedAt == null);
                if (await live.AnyAsync(c => c.Translations.Any(t => t.Slug == slug && locales.Contains(t.Locale)), cancellationToken))
                    return [];
                var owner = await live.SelectMany(c => c.SlugHistory.Where(h => h.Slug == slug && locales.Contains(h.Locale)), (c, h) => new { c.Id, h.ReplacedAt })
                    .OrderByDescending(x => x.ReplacedAt).Select(x => (Guid?)x.Id).FirstOrDefaultAsync(cancellationToken);
                return owner is null ? [] : await live.Where(c => c.Id == owner)
                    .SelectMany(c => c.Translations.Where(t => locales.Contains(t.Locale)), (_, t) => new LocaleSlug(t.Locale, t.Slug)).ToArrayAsync(cancellationToken);
            }
            default:
            {
                var live = db.Set<Taxon>().AsNoTracking().Where(x => x.Kind == kind && x.ArchivedAt == null);
                if (await live.AnyAsync(x => x.Translations.Any(t => t.Slug == slug && locales.Contains(t.Locale)), cancellationToken))
                    return [];
                var owner = await live.SelectMany(x => x.SlugHistory.Where(h => h.Slug == slug && locales.Contains(h.Locale)), (x, h) => new { x.Id, h.ReplacedAt })
                    .OrderByDescending(x => x.ReplacedAt).Select(x => (Guid?)x.Id).FirstOrDefaultAsync(cancellationToken);
                return owner is null ? [] : await live.Where(x => x.Id == owner)
                    .SelectMany(x => x.Translations.Where(t => locales.Contains(t.Locale)), (_, t) => new LocaleSlug(t.Locale, t.Slug)).ToArrayAsync(cancellationToken);
            }
        }
    }
}
