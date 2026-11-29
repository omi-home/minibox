using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products;

/// <summary>Ghi thay đổi nhạy cảm (giá, thông tin an toàn) của sản phẩm đang bán vào bản sửa chờ duyệt thay vì sửa thẳng (BR-CAT-05).</summary>
/// <param name="revisions">Repository bản sửa.</param>
/// <param name="user">Người gọi.</param>
/// <param name="clock">Đồng hồ.</param>
public sealed class RevisionStaging(IProductRevisionRepository revisions, ICurrentUser user, TimeProvider clock)
{
    /// <summary>Sản phẩm này có phải đi qua bản sửa không (đang ở <see cref="ProductStatuses.Published"/>).</summary>
    /// <param name="product">Sản phẩm.</param>
    /// <returns><c>true</c> nếu thay đổi nhạy cảm phải vào bản sửa.</returns>
    public static bool Required(Product product) => product.Status == ProductStatuses.Published;

    /// <summary>Áp <paramref name="stage"/> lên bản sửa đang mở của sản phẩm (tạo mới nếu chưa có) rồi lưu; bản đang bán không đổi.</summary>
    /// <param name="product">Sản phẩm đang bán.</param>
    /// <param name="stage">Thay đổi cần ghi.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Thành công; lỗi của <paramref name="stage"/>, <see cref="ProductErrors.RevisionLocked"/> khi bản sửa đang chờ duyệt, hoặc
    /// <see cref="ErrorType.Unauthorized"/> khi không xác định được người gọi.</returns>
    /// <remarks>ponytail: không kiểm phiên bản của client — bản sửa đóng gói mọi thay đổi gần nhất; hai lệnh song song tạo bản sửa vỡ unique index (500).</remarks>
    public async ValueTask<Result> StageAsync(Product product, Func<ProductRevision, Result> stage, CancellationToken cancellationToken)
    {
        if (string.IsNullOrEmpty(user.UserId))
            return Error.Unauthorized("Product.ActorUnknown", "Không xác định được người thực hiện.");
        var open = await revisions.GetOpenAsync(product.Id, cancellationToken);
        var revision = open ?? ProductRevision.Create(product.Id, user.UserId, clock.GetUtcNow());
        var staged = stage(revision);
        if (staged.IsFailure)
            return staged;
        if (open is null)
        {
            await revisions.AddAsync(revision, cancellationToken);
            return Result.Success();
        }
        return await revisions.UpdateAsync(revision, revision.Version, cancellationToken);
    }
}
