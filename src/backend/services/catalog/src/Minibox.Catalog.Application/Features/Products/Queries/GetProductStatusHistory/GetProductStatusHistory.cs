using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetProductStatusHistory;

/// <summary>Truy vấn lịch sử chuyển trạng thái của sản phẩm (ai, lúc nào, lý do); cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
public sealed record GetProductStatusHistory(Guid ProductId) : IQuery<ProductStatusChangeRow[]>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Đọc qua <see cref="IProductReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetProductStatusHistoryHandler(IProductReadService reader) : IQueryHandler<GetProductStatusHistory, ProductStatusChangeRow[]>
{
    /// <inheritdoc/>
    /// <returns>Lịch sử cũ trước; lỗi <see cref="ProductErrors.NotFound"/>.</returns>
    public async ValueTask<Result<ProductStatusChangeRow[]>> Handle(GetProductStatusHistory query, CancellationToken cancellationToken) =>
        await reader.GetStatusHistoryAsync(query.ProductId, cancellationToken) is { } rows ? rows : ProductErrors.NotFound;
}
