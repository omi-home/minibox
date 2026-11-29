using Microsoft.EntityFrameworkCore;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Files;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Repository <see cref="DigitalFile"/>.</summary>
/// <param name="db">DbContext của command.</param>
public sealed class DigitalFileRepository(CatalogDbContext db) : EfRepository<DigitalFile, Guid>(db), IDigitalFileRepository
{
    /// <inheritdoc/>
    public Task<bool> UploadUsedAsync(Guid uploadId, CancellationToken cancellationToken = default) =>
        Set.AsNoTracking().SelectMany(f => f.Versions).AnyAsync(v => v.UploadId == uploadId, cancellationToken);

    /// <inheritdoc/>
    public async Task<IReadOnlyList<DigitalFile>> ListByProductAsync(Guid productId, CancellationToken cancellationToken = default) =>
        await Set.Where(f => f.ProductId == productId).ToListAsync(cancellationToken);
}

/// <summary>Đọc file số bằng LINQ <c>AsNoTracking</c> chiếu thẳng ra DTO.</summary>
/// <param name="db">DbContext.</param>
public sealed class DigitalFileReadService(CatalogDbContext db) : IDigitalFileReadService
{
    /// <inheritdoc/>
    public Task<DigitalFileView[]> ListByProductAsync(Guid productId, CancellationToken cancellationToken = default) =>
        db.Set<DigitalFile>().AsNoTracking().Where(f => f.ProductId == productId).OrderBy(f => f.CreatedAt).ThenBy(f => f.Id)
            .Select(f => new DigitalFileView(f.Id, f.ProductId, f.VariantId, f.Name, f.Version,
                f.Versions.OrderBy(v => v.Number)
                    .Select(v => new FileVersionView(v.Number, v.UploadId, v.Sha256, v.Size, v.Kind, v.FileName, v.CreatedBy, v.CreatedAt)).ToArray(),
                f.Source == null ? null : new FileSourceDto(f.Source.Kind, f.Source.Owner, f.Source.SourceUrl, f.Source.License, f.Source.EvidenceUploadId,
                    f.Source.ValidUntil, f.Source.Scope, f.Source.Attribution, f.Source.PrintForSale, f.Source.DistributeFile,
                    f.Source.GrantBuyerPrintForSale, f.Source.ShareAlike),
                f.License == null ? null : new SaleLicenseDto(f.License.Kind, f.License.ForbidRedistribution, f.License.IncludeAttribution)))
            .ToArrayAsync(cancellationToken);
}
