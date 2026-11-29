using Microsoft.EntityFrameworkCore;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Repository <see cref="ProductGallery"/>.</summary>
/// <param name="db">DbContext của command.</param>
public sealed class ProductGalleryRepository(CatalogDbContext db) : EfRepository<ProductGallery, Guid>(db), IProductGalleryRepository;

/// <summary>Đọc media sản phẩm bằng LINQ <c>AsNoTracking</c> chiếu thẳng ra DTO.</summary>
/// <param name="db">DbContext.</param>
public sealed class ProductMediaReadService(CatalogDbContext db) : IProductMediaReadService
{
    /// <inheritdoc/>
    public async Task<ProductMediaView?> GetAsync(Guid productId, CancellationToken cancellationToken = default)
    {
        if (!await db.Set<Product>().AsNoTracking().AnyAsync(p => p.Id == productId, cancellationToken))
            return null;
        var view = await db.Set<ProductGallery>().AsNoTracking().Where(g => g.Id == productId)
            .Select(g => new ProductMediaView(g.Version,
                g.Items.OrderBy(m => m.Position)
                    .Select(m => new ProductMediaDto(m.MediaId, m.VariantId, m.Alt.OrderBy(a => a.Locale).Select(a => new LocalizedTextDto(a.Locale, a.Text)).ToArray()))
                    .ToArray(),
                g.Previews.OrderBy(p => p.Position)
                    .Select(p => new ProductPreviewView(ProductPreview.Bucket, "preview/" + p.Sha256 + ".glb", p.Sha256, p.VariantId)).ToArray()))
            .SingleOrDefaultAsync(cancellationToken);
        return view ?? new ProductMediaView(0, [], []);
    }
}
