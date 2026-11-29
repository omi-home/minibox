using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetVariantPriceHistory;

/// <summary>Truy vấn lịch sử đặt giá của biến thể (ai, lúc nào); cần quyền <see cref="CatalogPermissions.PriceWrite"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
public sealed record GetVariantPriceHistory(Guid ProductId, Guid VariantId) : IQuery<VariantPriceHistoryRow[]>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.PriceWrite;
}

/// <summary>Đọc qua <see cref="IProductReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetVariantPriceHistoryHandler(IProductReadService reader) : IQueryHandler<GetVariantPriceHistory, VariantPriceHistoryRow[]>
{
    /// <inheritdoc/>
    /// <returns>Lịch sử mới nhất trước; lỗi <see cref="ProductErrors.VariantNotFound"/>.</returns>
    public async ValueTask<Result<VariantPriceHistoryRow[]>> Handle(GetVariantPriceHistory query, CancellationToken cancellationToken) =>
        await reader.GetPriceHistoryAsync(query.ProductId, query.VariantId, cancellationToken) is { } rows ? rows : ProductErrors.VariantNotFound;
}
