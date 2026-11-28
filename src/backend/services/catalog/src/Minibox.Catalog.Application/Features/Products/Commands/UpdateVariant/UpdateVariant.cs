using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.UpdateVariant;

/// <summary>Lệnh sửa dữ liệu riêng của biến thể (chế độ theo dõi, khối lượng/kích thước, ảnh); SKU và tổ hợp không đổi.
/// Cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Data">Dữ liệu mới (thay trọn).</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record UpdateVariant(Guid ProductId, Guid VariantId, VariantDataDto Data, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Kiểm dữ liệu vào trước khi mở transaction.</summary>
public sealed class UpdateVariantValidator : AbstractValidator<UpdateVariant>
{
    /// <summary>Khai báo luật: có dữ liệu biến thể.</summary>
    public UpdateVariantValidator() => RuleFor(x => x.Data).VariantData();
}

/// <summary>Sửa biến thể qua aggregate <see cref="Product"/>.</summary>
/// <param name="products">Repository sản phẩm.</param>
public sealed class UpdateVariantHandler(IProductRepository products) : ICommandHandler<UpdateVariant>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, lỗi của <see cref="Product.UpdateVariant"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(UpdateVariant command, CancellationToken cancellationToken)
    {
        var product = await products.GetAsync(command.ProductId, cancellationToken);
        if (product is null)
            return ProductErrors.NotFound;
        var updated = product.UpdateVariant(command.VariantId, command.Data.ToDomain());
        return updated.IsFailure ? updated : await products.UpdateAsync(product, command.Version, cancellationToken);
    }
}
