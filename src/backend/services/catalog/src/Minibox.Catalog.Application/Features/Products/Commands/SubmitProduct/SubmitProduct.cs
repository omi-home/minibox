using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.SubmitProduct;

/// <summary>Lệnh gửi sản phẩm đi duyệt (draft/rejected → in_review); cần quyền <see cref="CatalogPermissions.ProductSubmit"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Version">Phiên bản lúc tải.</param>
public sealed record SubmitProduct(Guid ProductId, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductSubmit;
}

/// <summary>Gửi duyệt qua <see cref="Product.Transition"/>; người gửi lấy từ access token. Nhóm bắt buộc thông tin an toàn mà sản phẩm chưa có thì chặn.</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="types">Repository nhóm sản phẩm.</param>
/// <param name="user">Người gọi.</param>
/// <param name="clock">Đồng hồ.</param>
public sealed class SubmitProductHandler(IProductRepository products, IProductTypeRepository types, ICurrentUser user, TimeProvider clock) : ICommandHandler<SubmitProduct>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, <see cref="ProductErrors.SafetyInfoMissing"/>, lỗi của <see cref="Product.Transition"/>, xung đột phiên bản
    /// hoặc <see cref="ErrorType.Unauthorized"/> khi không xác định được người gọi.</returns>
    public ValueTask<Result> Handle(SubmitProduct command, CancellationToken cancellationToken) =>
        ProductTransitions.ApplyAsync(products, user, clock, command.ProductId, ProductActions.Submit, null, command.Version, cancellationToken,
            async product => await types.GetAsync(product.ProductTypeId, cancellationToken) is { } type && product.MissingSafetyInfo(type)
                ? ProductErrors.SafetyInfoMissing
                : Result.Success());
}
