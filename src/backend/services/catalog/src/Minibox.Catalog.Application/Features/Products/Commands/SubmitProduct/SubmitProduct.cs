using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Files;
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

/// <summary>Gửi duyệt qua <see cref="Product.Transition"/>; người gửi lấy từ access token. Chặn khi nhóm bắt buộc thông tin an toàn mà sản phẩm chưa có,
/// hoặc file số của sản phẩm thiếu hồ sơ nguồn/bằng chứng/quyền (<see cref="DigitalFile.PublishBlocker"/>).</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="types">Repository nhóm sản phẩm.</param>
/// <param name="files">Repository file số.</param>
/// <param name="user">Người gọi.</param>
/// <param name="clock">Đồng hồ.</param>
public sealed class SubmitProductHandler(IProductRepository products, IProductTypeRepository types, IDigitalFileRepository files, ICurrentUser user, TimeProvider clock) : ICommandHandler<SubmitProduct>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, <see cref="ProductErrors.SafetyInfoMissing"/>, <see cref="DigitalFileErrors.RightsMissing"/>, lỗi của <see cref="Product.Transition"/>, xung đột phiên bản
    /// hoặc <see cref="ErrorType.Unauthorized"/> khi không xác định được người gọi.</returns>
    public ValueTask<Result> Handle(SubmitProduct command, CancellationToken cancellationToken) =>
        ProductTransitions.ApplyAsync(products, user, clock, command.ProductId, ProductActions.Submit, null, command.Version, cancellationToken,
            async product =>
            {
                if (await types.GetAsync(product.ProductTypeId, cancellationToken) is { } type && product.MissingSafetyInfo(type))
                    return ProductErrors.SafetyInfoMissing;
                var today = DateOnly.FromDateTime(clock.GetUtcNow().UtcDateTime);
                return (await files.ListByProductAsync(product.Id, cancellationToken)).Select(f => f.PublishBlocker(today)).FirstOrDefault(e => e is not null)
                    is { } blocked ? blocked : Result.Success();
            });
}
