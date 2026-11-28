using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.SetVariantActive;

/// <summary>Lệnh vô hiệu (không đặt mới, không hiện để chọn) hoặc kích hoạt lại biến thể; cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Active"><c>true</c> = kích hoạt, <c>false</c> = vô hiệu.</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record SetVariantActive(Guid ProductId, Guid VariantId, bool Active, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Đổi trạng thái hoạt động của biến thể qua aggregate <see cref="Product"/>; service khác nhận <c>catalog.VariantChanged.v1</c>.</summary>
/// <param name="products">Repository sản phẩm.</param>
public sealed class SetVariantActiveHandler(IProductRepository products) : ICommandHandler<SetVariantActive>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, <see cref="ProductErrors.VariantNotFound"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(SetVariantActive command, CancellationToken cancellationToken)
    {
        var product = await products.GetAsync(command.ProductId, cancellationToken);
        if (product is null)
            return ProductErrors.NotFound;
        var changed = product.SetVariantActive(command.VariantId, command.Active);
        return changed.IsFailure ? changed : await products.UpdateAsync(product, command.Version, cancellationToken);
    }
}
