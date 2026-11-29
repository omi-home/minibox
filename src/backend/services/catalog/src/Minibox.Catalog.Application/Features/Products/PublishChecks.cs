using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Files;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products;

/// <summary>Kiểm sản phẩm đủ điều kiện gửi duyệt/xuất bản (BR-CAT-05): giá, biến thể, media, thuộc tính bắt buộc, thông tin an toàn
/// (<see cref="Product.SubmissionGaps"/>) và nguồn quyền của file số (<see cref="DigitalFile.PublishBlocker"/>).</summary>
/// <param name="types">Repository nhóm sản phẩm.</param>
/// <param name="galleries">Repository media.</param>
/// <param name="files">Repository file số.</param>
/// <param name="clock">Đồng hồ.</param>
public sealed class PublishChecks(IProductTypeRepository types, IProductGalleryRepository galleries, IDigitalFileRepository files, TimeProvider clock)
{
    /// <summary>Kiểm một sản phẩm; hành động sai luồng ở trạng thái hiện tại thì bỏ qua để máy trạng thái trả <see cref="ProductErrors.TransitionInvalid"/>.</summary>
    /// <param name="product">Sản phẩm.</param>
    /// <param name="action">Hành động sắp thực hiện.</param>
    /// <param name="cancellationToken">Huỷ.</param>
    /// <returns>Thành công, hoặc <see cref="ProductErrors.SubmissionIncomplete"/> kèm mọi mục thiếu (<c>file_rights:{fileId}</c> cho file thiếu hồ sơ/quyền).</returns>
    public async ValueTask<Result> CheckAsync(Product product, string action, CancellationToken cancellationToken)
    {
        if (!product.Allows(action))
            return Result.Success();
        var gaps = new List<string>();
        if (await types.GetAsync(product.ProductTypeId, cancellationToken) is { } type)
            gaps.AddRange(product.SubmissionGaps(type, (await galleries.GetAsync(product.Id, cancellationToken))?.Items.Count > 0));
        var today = DateOnly.FromDateTime(clock.GetUtcNow().UtcDateTime);
        gaps.AddRange((await files.ListByProductAsync(product.Id, cancellationToken)).Where(f => f.PublishBlocker(today) is not null).Select(f => "file_rights:" + f.Id));
        return gaps.Count == 0 ? Result.Success() : ProductErrors.SubmissionIncomplete(gaps);
    }
}
