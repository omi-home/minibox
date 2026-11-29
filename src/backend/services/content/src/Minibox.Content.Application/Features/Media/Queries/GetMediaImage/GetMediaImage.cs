using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Content.Application.Abstractions;
using Minibox.Content.Domain.Errors;

namespace Minibox.Content.Application.Features.Media.Queries.GetMediaImage;

/// <summary>Truy vấn trạng thái và các bản công khai của ảnh; cần quyền <see cref="ContentPermissions.MediaManage"/>.</summary>
/// <param name="MediaId">Ảnh.</param>
public sealed record GetMediaImage(Guid MediaId) : IQuery<MediaImageView>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => ContentPermissions.MediaManage;
}

/// <summary>Đọc qua <see cref="IMediaReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetMediaImageHandler(IMediaReadService reader) : IQueryHandler<GetMediaImage, MediaImageView>
{
    /// <inheritdoc/>
    /// <returns>Ảnh; lỗi <see cref="MediaErrors.NotFound"/>.</returns>
    public async ValueTask<Result<MediaImageView>> Handle(GetMediaImage query, CancellationToken cancellationToken) =>
        await reader.GetAsync(query.MediaId, cancellationToken) is { } view ? view : MediaErrors.NotFound;
}
