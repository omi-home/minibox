using Microsoft.EntityFrameworkCore;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Content.Application.Abstractions;
using Minibox.Content.Domain.Aggregates.Media;

namespace Minibox.Content.Infrastructure.Persistence;

/// <summary>Repository <see cref="MediaImage"/>.</summary>
/// <param name="db">DbContext của command.</param>
public sealed class MediaImageRepository(ContentDbContext db) : EfRepository<MediaImage, Guid>(db), IMediaImageRepository;

/// <summary>Đọc ảnh bằng LINQ <c>AsNoTracking</c> chiếu thẳng ra DTO.</summary>
/// <param name="db">DbContext.</param>
public sealed class MediaReadService(ContentDbContext db) : IMediaReadService
{
    /// <inheritdoc/>
    public Task<MediaImageView?> GetAsync(Guid id, CancellationToken cancellationToken = default) =>
        db.Set<MediaImage>().AsNoTracking().Where(m => m.Id == id)
            .Select(m => new MediaImageView(m.Id, m.FileName, m.Status, m.RejectReason, m.Width, m.Height,
                m.Renditions.OrderBy(r => r.Width).ThenBy(r => r.Format)
                    .Select(r => new MediaRenditionView(r.Width, r.Height, r.Format, "/media/" + r.Key.Substring(ContentMedia.PublicPrefix.Length), r.Size))
                    .ToArray()))
            .SingleOrDefaultAsync(cancellationToken);
}
