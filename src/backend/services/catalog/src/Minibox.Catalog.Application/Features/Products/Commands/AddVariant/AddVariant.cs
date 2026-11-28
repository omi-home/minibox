using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.AddVariant;

/// <summary>Lệnh tạo biến thể cho một tổ hợp được chọn; cần quyền <see cref="CatalogPermissions.ProductManage"/>, gửi lặp cùng <c>Idempotency-Key</c> trả lại Id lần đầu.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Sku">SKU (không phân biệt hoa thường, lưu chữ hoa), duy nhất toàn hệ thống.</param>
/// <param name="Options">Tổ hợp: đúng một giá trị cho mỗi thuộc tính tạo biến thể của nhóm.</param>
/// <param name="Data">Dữ liệu riêng.</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
/// <param name="IdempotencyKey">Khoá do client sinh (header <c>Idempotency-Key</c>).</param>
public sealed record AddVariant(Guid ProductId, string Sku, VariantOptionDto[] Options, VariantDataDto Data, long Version, string IdempotencyKey)
    : ICommand<Guid>, IIdempotentCommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Kiểm dữ liệu vào trước khi mở transaction.</summary>
public sealed class AddVariantValidator : AbstractValidator<AddVariant>
{
    /// <summary>Khai báo luật: có SKU, tổ hợp không quá <see cref="ProductRules.MaxAttributes"/> phần tử, có dữ liệu biến thể.</summary>
    public AddVariantValidator()
    {
        RuleFor(x => x.Sku).NotEmpty();
        RuleFor(x => x.Options).NotNull().Must(x => x.Length <= ProductRules.MaxAttributes);
        RuleFor(x => x.Data).VariantData();
    }
}

/// <summary>Thêm biến thể qua aggregate <see cref="Product"/>, kiểm SKU không trùng toàn hệ thống.</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="types">Repository nhóm sản phẩm.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class AddVariantHandler(IProductRepository products, IProductTypeRepository types, TimeProvider time) : ICommandHandler<AddVariant, Guid>
{
    /// <inheritdoc/>
    /// <returns>Id biến thể mới; lỗi <see cref="ProductErrors.NotFound"/>, lỗi của <see cref="Product.AddVariant"/>, <see cref="ProductErrors.SkuTaken"/>
    /// hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result<Guid>> Handle(AddVariant command, CancellationToken cancellationToken)
    {
        var product = await products.GetAsync(command.ProductId, cancellationToken);
        if (product is null)
            return ProductErrors.NotFound;
        var type = await types.GetAsync(product.ProductTypeId, cancellationToken);
        var variant = product.AddVariant(type!, command.Sku, VariantOptionDto.ToDomain(command.Options), command.Data.ToDomain(), time.GetUtcNow());
        if (variant.IsFailure)
            return variant.Error;
        if (await products.SkuTakenAsync(variant.Value.Id, variant.Value.Sku, cancellationToken))
            return ProductErrors.SkuTaken;
        var saved = await products.UpdateAsync(product, command.Version, cancellationToken);
        return saved.IsFailure ? saved.Error : variant.Value.Id;
    }
}
