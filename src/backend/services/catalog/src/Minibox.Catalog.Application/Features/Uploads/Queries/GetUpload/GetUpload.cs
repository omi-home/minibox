using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Uploads.Queries.GetUpload;

/// <summary>Truy vấn trạng thái upload; cần quyền <see cref="CatalogPermissions.FileManage"/>.</summary>
/// <param name="UploadId">Upload.</param>
public sealed record GetUpload(Guid UploadId) : IQuery<FileUploadView>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.FileManage;
}

/// <summary>Đọc qua <see cref="IFileUploadReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetUploadHandler(IFileUploadReadService reader) : IQueryHandler<GetUpload, FileUploadView>
{
    /// <inheritdoc/>
    /// <returns>Trạng thái; lỗi <see cref="UploadErrors.NotFound"/>.</returns>
    public async ValueTask<Result<FileUploadView>> Handle(GetUpload query, CancellationToken cancellationToken) =>
        await reader.GetAsync(query.UploadId, cancellationToken) is { } view ? view : UploadErrors.NotFound;
}
