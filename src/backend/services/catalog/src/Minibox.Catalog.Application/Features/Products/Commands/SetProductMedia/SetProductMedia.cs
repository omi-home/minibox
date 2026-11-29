using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.ProductTypes.Commands.SetProductTypeSafety;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.SetProductMedia;

/// <summary>Lệnh thay danh sách ảnh công khai của sản phẩm (thứ tự = thứ tự mảng); cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Media">Ảnh mới, mỗi ảnh tham chiếu id media của service content kèm alt theo locale.</param>
/// <param name="Version">Phiên bản media lúc tải (0 khi sản phẩm chưa có media).</param>
public sealed record SetProductMedia(Guid ProductId, ProductMediaDto[] Media, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Chặn payload phình trước khi mở transaction (chi tiết do aggregate kiểm).</summary>
public sealed class SetProductMediaValidator : AbstractValidator<SetProductMedia>
{
    /// <summary>Khai báo luật: tối đa <see cref="ProductGallery.MaxItems"/> ảnh, mỗi ảnh tối đa 50 bản dịch alt.</summary>
    public SetProductMediaValidator()
    {
        RuleFor(x => x.Media).Must(m => m is null || m.Length <= ProductGallery.MaxItems);
        RuleForEach(x => x.Media).Must(m => m?.Alt is null || m.Alt.Length <= 50);
    }
}

/// <summary>Đặt qua <see cref="ProductGallery.SetMedia"/>; tạo bộ media ở lần đầu.</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="galleries">Repository media.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class SetProductMediaHandler(IProductRepository products, IProductGalleryRepository galleries, TimeProvider time) : ICommandHandler<SetProductMedia>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, lỗi của <see cref="ProductGallery.SetMedia"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(SetProductMedia command, CancellationToken cancellationToken)
    {
        if (await products.GetAsync(command.ProductId, cancellationToken) is not { } product)
            return ProductErrors.NotFound;
        var existing = await galleries.GetAsync(product.Id, cancellationToken);
        var gallery = existing ?? ProductGallery.Create(product.Id);
        var input = (command.Media ?? []).Select(m => m is null ? null! : new MediaInput(m.MediaId, m.VariantId, SetProductTypeSafetyHandler.ToDomain(m.Alt))).ToArray();
        var set = gallery.SetMedia(input, product.Variants.Select(v => v.Id).ToArray(), time.GetUtcNow());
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
