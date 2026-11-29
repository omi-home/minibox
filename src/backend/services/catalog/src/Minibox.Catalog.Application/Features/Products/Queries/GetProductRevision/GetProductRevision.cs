using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetProductRevision;

/// <summary>Truy vấn khác biệt giữa bản sửa đang mở và bản đang bán; cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
public sealed record GetProductRevision(Guid ProductId) : IQuery<ProductRevisionDiff>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Đọc qua <see cref="IProductRevisionReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetProductRevisionHandler(IProductRevisionReadService reader) : IQueryHandler<GetProductRevision, ProductRevisionDiff>
{
    /// <inheritdoc/>
    /// <returns>Khác biệt; lỗi <see cref="ProductErrors.RevisionNotFound"/> khi không có bản sửa đang mở.</returns>
    public async ValueTask<Result<ProductRevisionDiff>> Handle(GetProductRevision query, CancellationToken cancellationToken) =>
        await reader.GetOpenDiffAsync(query.ProductId, cancellationToken) is { } diff ? diff : ProductErrors.RevisionNotFound;
}
