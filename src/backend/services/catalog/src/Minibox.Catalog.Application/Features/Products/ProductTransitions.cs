using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products;

/// <summary>Phần chung của lệnh chuyển trạng thái sản phẩm: tải, chuyển, ghi.</summary>
internal static class ProductTransitions
{
    public static async ValueTask<Result> ApplyAsync(IProductRepository products, ICurrentUser user, TimeProvider clock, Guid productId, string action,
        string? reason, long version, CancellationToken cancellationToken, Func<Product, ValueTask<Result>>? guard = null)
    {
        if (string.IsNullOrEmpty(user.UserId))
            return Error.Unauthorized("Product.ActorUnknown", "Không xác định được người thực hiện.");
        var product = await products.GetAsync(productId, cancellationToken);
        if (product is null)
            return ProductErrors.NotFound;
        if (guard is not null && await guard(product) is { IsFailure: true } blocked)
            return blocked;
        var moved = product.Transition(action, user.UserId, reason, clock.GetUtcNow());
        return moved.IsFailure ? moved : await products.UpdateAsync(product, version, cancellationToken);
    }
}
