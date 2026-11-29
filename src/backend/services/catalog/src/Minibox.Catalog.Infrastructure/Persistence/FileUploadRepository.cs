using Microsoft.EntityFrameworkCore;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Uploads;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Repository <see cref="FileUpload"/>.</summary>
/// <param name="db">DbContext của command.</param>
public sealed class FileUploadRepository(CatalogDbContext db) : EfRepository<FileUpload, Guid>(db), IFileUploadRepository;

/// <summary>Đọc upload bằng LINQ <c>AsNoTracking</c> chiếu thẳng ra DTO.</summary>
/// <param name="db">DbContext.</param>
public sealed class FileUploadReadService(CatalogDbContext db) : IFileUploadReadService
{
    /// <inheritdoc/>
    public Task<FileUploadView?> GetAsync(Guid id, CancellationToken cancellationToken = default) =>
        db.Set<FileUpload>().AsNoTracking().Where(u => u.Id == id)
            .Select(u => new FileUploadView(u.Id, u.Purpose, u.FileName, u.ContentType, u.DeclaredSize, u.Status, u.RejectReason, u.Sha256, u.CreatedAt))
            .SingleOrDefaultAsync(cancellationToken);
}
