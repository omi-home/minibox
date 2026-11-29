using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;

namespace Minibox.Catalog.Application.Features.Files.Queries.ListProductFiles;

/// <summary>Truy vấn file số của sản phẩm kèm mọi phiên bản; cần quyền <see cref="CatalogPermissions.FileManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
public sealed record ListProductFiles(Guid ProductId) : IQuery<DigitalFileView[]>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.FileManage;
}

/// <summary>Đọc qua <see cref="IDigitalFileReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class ListProductFilesHandler(IDigitalFileReadService reader) : IQueryHandler<ListProductFiles, DigitalFileView[]>
{
    /// <inheritdoc/>
    /// <returns>Danh sách (rỗng nếu sản phẩm chưa có file).</returns>
    public async ValueTask<Result<DigitalFileView[]>> Handle(ListProductFiles query, CancellationToken cancellationToken) =>
        await reader.ListByProductAsync(query.ProductId, cancellationToken);
}
