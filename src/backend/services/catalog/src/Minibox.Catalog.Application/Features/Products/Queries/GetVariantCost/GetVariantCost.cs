using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetVariantCost;

/// <summary>Truy vấn cấu phần chi phí ước tính của biến thể (nội bộ, không công khai); cần quyền <see cref="CatalogPermissions.PriceWrite"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
public sealed record GetVariantCost(Guid ProductId, Guid VariantId) : IQuery<VariantCostView>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.PriceWrite;
}

/// <summary>Đọc qua <see cref="IProductReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetVariantCostHandler(IProductReadService reader) : IQueryHandler<GetVariantCost, VariantCostView>
{
    /// <inheritdoc/>
    /// <returns>Cấu phần kèm tổng; lỗi <see cref="ProductErrors.VariantNotFound"/> hoặc <see cref="ProductErrors.CostNotEstimated"/>.</returns>
    public async ValueTask<Result<VariantCostView>> Handle(GetVariantCost query, CancellationToken cancellationToken) =>
        await reader.GetCostAsync(query.ProductId, query.VariantId, cancellationToken) switch
        {
            (false, _) => ProductErrors.VariantNotFound,
            (_, null) => ProductErrors.CostNotEstimated,
            (_, { } cost) => cost,
        };
}
