using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.SetVariantCost;

/// <summary>Lệnh thay trọn cấu phần chi phí ước tính (VND) của biến thể; không đổi giá bán. Cần quyền <see cref="CatalogPermissions.PriceWrite"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Material">Vật liệu.</param>
/// <param name="Machine">Máy.</param>
/// <param name="Labor">Nhân công.</param>
/// <param name="Parts">Linh kiện.</param>
/// <param name="PostProcessing">Hậu xử lý.</param>
/// <param name="Waste">Hao hụt.</param>
/// <param name="Packaging">Đóng gói.</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record SetVariantCost(Guid ProductId, Guid VariantId, long Material, long Machine, long Labor, long Parts, long PostProcessing, long Waste,
    long Packaging, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.PriceWrite;
}

/// <summary>Ghi chi phí qua aggregate <see cref="Product"/>.</summary>
/// <param name="products">Repository sản phẩm.</param>
public sealed class SetVariantCostHandler(IProductRepository products) : ICommandHandler<SetVariantCost>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, lỗi của <see cref="Product.SetVariantCost"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(SetVariantCost command, CancellationToken cancellationToken)
    {
        var product = await products.GetAsync(command.ProductId, cancellationToken);
        if (product is null)
            return ProductErrors.NotFound;
        var events = product.DomainEvents.Count;
        var set = product.SetVariantCost(command.VariantId,
            new CostEstimate(command.Material, command.Machine, command.Labor, command.Parts, command.PostProcessing, command.Waste, command.Packaging));
        if (set.IsFailure || product.DomainEvents.Count == events) // không đổi: không ghi, không kiểm phiên bản
            return set;
        return await products.UpdateAsync(product, command.Version, cancellationToken);
    }
}
