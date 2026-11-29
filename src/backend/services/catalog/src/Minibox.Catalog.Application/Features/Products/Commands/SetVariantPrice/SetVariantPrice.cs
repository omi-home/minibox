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

/// <summary>Đặt giá qua aggregate <see cref="Product"/>; người đặt lấy từ access token (bắt buộc có).</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="staging">Ghi vào bản sửa khi sản phẩm đang bán.</param>
/// <param name="user">Người gọi.</param>
/// <param name="clock">Đồng hồ.</param>
public sealed class SetVariantPriceHandler(IProductRepository products, RevisionStaging staging, ICurrentUser user, TimeProvider clock) : ICommandHandler<SetVariantPrice>
{
    /// <inheritdoc/>
    /// <returns>Thành công (cùng giá thì không ghi gì); lỗi <see cref="ProductErrors.NotFound"/>, lỗi của <see cref="Product.SetVariantPrice"/>,
    /// xung đột phiên bản hoặc <see cref="ErrorType.Unauthorized"/> khi không xác định được người gọi.</returns>
    public async ValueTask<Result> Handle(SetVariantPrice command, CancellationToken cancellationToken)
    {
        if (string.IsNullOrEmpty(user.UserId))
            return Error.Unauthorized("Product.ActorUnknown", "Không xác định được người đặt giá.");
        var product = await products.GetAsync(command.ProductId, cancellationToken);
        if (product is null)
            return ProductErrors.NotFound;
        if (RevisionStaging.Required(product)) // bản đang bán giữ nguyên tới khi bản sửa được duyệt
            return await staging.StageAsync(product, r => r.StagePrice(product, command.VariantId, command.Price), cancellationToken);
        var events = product.DomainEvents.Count;
        var set = product.SetVariantPrice(command.VariantId, command.Price, user.UserId, clock.GetUtcNow());
        if (set.IsFailure || product.DomainEvents.Count == events) // cùng giá: không ghi, không kiểm phiên bản
            return set;
        return await products.UpdateAsync(product, command.Version, cancellationToken);
    }
}
