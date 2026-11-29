using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.SetVariantPrice;

/// <summary>Lệnh đặt giá bán (VND) của biến thể; cần quyền <see cref="CatalogPermissions.PriceWrite"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Price">Giá mới, 1..<see cref="Product.MaxPrice"/>.</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record SetVariantPrice(Guid ProductId, Guid VariantId, long Price, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.PriceWrite;
}

/// <summary>Đặt giá qua aggregate <see cref="Product"/>; người đặt lấy từ access token.</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="user">Người gọi.</param>
/// <param name="clock">Đồng hồ.</param>
public sealed class SetVariantPriceHandler(IProductRepository products, ICurrentUser user, TimeProvider clock) : ICommandHandler<SetVariantPrice>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, lỗi của <see cref="Product.SetVariantPrice"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(SetVariantPrice command, CancellationToken cancellationToken)
    {
        var product = await products.GetAsync(command.ProductId, cancellationToken);
        if (product is null)
            return ProductErrors.NotFound;
        var set = product.SetVariantPrice(command.VariantId, command.Price, user.UserId ?? "system", clock.GetUtcNow());
        return set.IsFailure ? set : await products.UpdateAsync(product, command.Version, cancellationToken);
    }
}
