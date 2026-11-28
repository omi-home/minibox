using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetVariantBarcode;

/// <summary>Truy vấn mã vạch/QR (SVG) sinh từ SKU của biến thể để in nhãn; cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Kind">Loại mã (<see cref="BarcodeKinds"/>).</param>
public sealed record GetVariantBarcode(Guid ProductId, Guid VariantId, string Kind) : IQuery<string>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Kiểm dữ liệu vào.</summary>
public sealed class GetVariantBarcodeValidator : AbstractValidator<GetVariantBarcode>
{
    /// <summary>Khai báo luật: loại mã thuộc <see cref="BarcodeKinds.All"/>.</summary>
    public GetVariantBarcodeValidator() =>
        RuleFor(x => x.Kind).Must(k => BarcodeKinds.All.Contains(k)).WithMessage($"kind phải là {string.Join(" hoặc ", BarcodeKinds.All)}.");
}

/// <summary>Đọc SKU qua <see cref="IProductReadService"/> rồi vẽ bằng <see cref="IBarcodeRenderer"/>.</summary>
/// <param name="reader">Port đọc sản phẩm.</param>
/// <param name="renderer">Port vẽ mã.</param>
public sealed class GetVariantBarcodeHandler(IProductReadService reader, IBarcodeRenderer renderer) : IQueryHandler<GetVariantBarcode, string>
{
    /// <inheritdoc/>
    /// <returns>Tài liệu SVG mã hoá đúng SKU; lỗi <see cref="ProductErrors.VariantNotFound"/>.</returns>
    public async ValueTask<Result<string>> Handle(GetVariantBarcode query, CancellationToken cancellationToken) =>
        await reader.GetSkuAsync(query.ProductId, query.VariantId, cancellationToken) is { } sku
            ? renderer.Svg(query.Kind, sku)
            : ProductErrors.VariantNotFound;
}
