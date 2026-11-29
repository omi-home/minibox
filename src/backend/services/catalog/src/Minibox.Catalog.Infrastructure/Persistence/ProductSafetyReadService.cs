using Microsoft.EntityFrameworkCore;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Đọc hồ sơ an toàn bằng LINQ <c>AsNoTracking</c> chiếu thẳng ra DTO.</summary>
/// <param name="db">DbContext.</param>
public sealed class ProductSafetyReadService(CatalogDbContext db) : IProductSafetyReadService
{
    /// <inheritdoc/>
    public async Task<ProductSafetyAdminView?> GetAsync(Guid productId, bool publishedOnly, CancellationToken cancellationToken = default)
    {
        var product = await db.Set<Product>().AsNoTracking()
            .Where(p => p.Id == productId && (!publishedOnly || p.Status == ProductStatuses.Published))
            .Select(p => new
            {
                p.ProductTypeId,
                Usage = p.Usage.Select(u => new LocalizedTextDto(u.Locale, u.Text)).ToArray(),
                Claims = p.SafetyClaims.OrderBy(c => c.SortOrder)
                    .Select(c => new SafetyClaimDto(c.Kind, c.EvidenceUploadId, c.Statements.Select(s => new LocalizedTextDto(s.Locale, s.Statement)).ToArray()))
                    .ToArray(),
            })
            .SingleOrDefaultAsync(cancellationToken);
        if (product is null)
            return null;
        var type = await db.Set<ProductType>().AsNoTracking().Where(t => t.Id == product.ProductTypeId)
            .Select(t => new { t.RequiresSafetyInfo, Warnings = t.Warnings.Select(w => new LocalizedTextDto(w.Locale, w.Text)).ToArray() })
            .SingleAsync(cancellationToken);
        return new ProductSafetyAdminView(type.RequiresSafetyInfo, type.Warnings, product.Usage, product.Claims);
    }
}
