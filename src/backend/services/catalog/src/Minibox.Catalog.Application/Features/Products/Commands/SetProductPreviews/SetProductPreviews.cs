using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.SetProductPreviews;

/// <summary>Lệnh thay danh sách asset xem trước 3D (bucket <c>catalog-preview</c>) của sản phẩm; cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Previews">Asset mới, chỉ gồm mã băm (key do hệ thống suy ra, không nhận từ client).</param>
/// <param name="Version">Phiên bản media lúc tải (0 khi sản phẩm chưa có media).</param>
public sealed record SetProductPreviews(Guid ProductId, ProductPreviewDto[] Previews, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Chặn payload phình trước khi mở transaction.</summary>
public sealed class SetProductPreviewsValidator : AbstractValidator<SetProductPreviews>
{
    /// <summary>Khai báo luật: tối đa <see cref="ProductGallery.MaxItems"/> asset.</summary>
    public SetProductPreviewsValidator() =>
        RuleFor(x => x.Previews).Must(p => p is null || p.Length <= ProductGallery.MaxItems);
}

/// <summary>Đặt qua <see cref="ProductGallery.SetPreviews"/>; tạo bộ media ở lần đầu.</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="galleries">Repository media.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class SetProductPreviewsHandler(IProductRepository products, IProductGalleryRepository galleries, TimeProvider time) : ICommandHandler<SetProductPreviews>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, lỗi của <see cref="ProductGallery.SetPreviews"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(SetProductPreviews command, CancellationToken cancellationToken)
    {
        if (await products.GetAsync(command.ProductId, cancellationToken) is not { } product)
            return ProductErrors.NotFound;
        var existing = await galleries.GetAsync(product.Id, cancellationToken);
        var gallery = existing ?? ProductGallery.Create(product.Id);
        var input = (command.Previews ?? []).Select(p => p is null ? null! : new PreviewInput(p.Sha256, p.VariantId)).ToArray();
        var set = gallery.SetPreviews(input, product.Variants.Select(v => v.Id).ToArray(), time.GetUtcNow());
        if (set.IsFailure)
            return set;
        if (existing is null)
        {
            await galleries.AddAsync(gallery, cancellationToken);
            return Result.Success();
        }
        return await galleries.UpdateAsync(gallery, command.Version, cancellationToken);
    }
}
