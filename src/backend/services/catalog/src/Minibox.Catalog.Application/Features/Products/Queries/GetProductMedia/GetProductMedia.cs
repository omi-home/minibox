using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetProductMedia;

/// <summary>Truy vấn ảnh công khai và asset xem trước của sản phẩm cho trang quản trị; cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
public sealed record GetProductMedia(Guid ProductId) : IQuery<ProductMediaView>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Đọc qua <see cref="IProductMediaReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetProductMediaHandler(IProductMediaReadService reader) : IQueryHandler<GetProductMedia, ProductMediaView>
{
    /// <inheritdoc/>
    /// <returns>Media; lỗi <see cref="ProductErrors.NotFound"/>.</returns>
    public async ValueTask<Result<ProductMediaView>> Handle(GetProductMedia query, CancellationToken cancellationToken) =>
        await reader.GetAsync(query.ProductId, cancellationToken) is { } view ? view : ProductErrors.NotFound;
}
