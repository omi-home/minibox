using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Domain.Aggregates.Products;

/// <summary>Trạng thái bản sửa (giá trị cột <c>product_revision.status</c>).</summary>
public static class RevisionStatuses
{
    /// <summary>Đang soạn.</summary>
    public const string Draft = "draft";

    /// <summary>Chờ duyệt.</summary>
    public const string InReview = "in_review";

    /// <summary>Bị từ chối, sửa tiếp được.</summary>
    public const string Rejected = "rejected";

    /// <summary>Đã duyệt và áp vào sản phẩm.</summary>
    public const string Applied = "applied";
}

/// <summary>Giá mới của một biến thể trong bản sửa.</summary>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Price">Giá (VND).</param>
public sealed record PriceChange(Guid VariantId, long Price);

/// <summary>Bộ thông tin sử dụng/tuyên bố an toàn mới trong bản sửa (thay hết bộ cũ khi duyệt).</summary>
/// <param name="Usage">Thông tin sử dụng đã chuẩn hoá.</param>
/// <param name="Claims">Tuyên bố đã chuẩn hoá.</param>
public sealed record SafetyChange(IReadOnlyList<LocalizedText> Usage, IReadOnlyList<SafetyClaimInput> Claims);

/// <summary>Đã tạo/đổi trạng thái bản sửa (ghi audit).</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="RevisionId">Bản sửa.</param>
/// <param name="Status">Trạng thái mới (<see cref="RevisionStatuses"/>).</param>
/// <param name="Actor">Người thực hiện.</param>
/// <param name="Reason">Lý do từ chối nếu có.</param>
public sealed record ProductRevisionChanged(Guid ProductId, Guid RevisionId, string Status, string Actor, string? Reason) : IDomainEvent;

/// <summary>Bản sửa chờ duyệt của sản phẩm đang bán (BR-CAT-05): giá/thông tin an toàn mới được giữ ở đây, bản <c>published</c> không đổi cho tới khi
/// duyệt. Mỗi sản phẩm tối đa một bản sửa chưa áp dụng; bảng <c>product_revision</c>.</summary>
public sealed class ProductRevision : AggregateRoot<Guid>
{
    ProductRevision(Guid id) : base(id) { }

    /// <summary>Sản phẩm được sửa.</summary>
    public Guid ProductId { get; private set; }

    /// <summary>Trạng thái (<see cref="RevisionStatuses"/>).</summary>
    public string Status { get; private set; } = RevisionStatuses.Draft;

    /// <summary>Người tạo bản sửa (<c>sub</c>).</summary>
    public string CreatedBy { get; private set; } = "";

    /// <summary>Người gửi duyệt gần nhất; <c>null</c> khi chưa gửi.</summary>
    public string? SubmittedBy { get; private set; }

    /// <summary>Lý do từ chối gần nhất.</summary>
    public string? RejectReason { get; private set; }

    /// <summary>Giá mới theo biến thể (cột jsonb).</summary>
    public IReadOnlyList<PriceChange> Prices { get; private set; } = [];

    /// <summary>Thông tin an toàn mới; <c>null</c> = không đổi (cột jsonb).</summary>
    public SafetyChange? Safety { get; private set; }

    /// <summary>Phiên bản (cột <c>version</c>).</summary>
    public long Version { get; private set; }

    /// <summary>Tạo bản sửa trống cho sản phẩm.</summary>
    /// <param name="productId">Sản phẩm đang bán.</param>
    /// <param name="actor">Người tạo.</param>
    /// <param name="now">Thời điểm (sinh UUIDv7).</param>
    /// <returns>Bản sửa <c>draft</c>.</returns>
    public static ProductRevision Create(Guid productId, string actor, DateTimeOffset now)
    {
        var revision = new ProductRevision(Guid.CreateVersion7(now)) { ProductId = productId, CreatedBy = actor };
        revision.Raise(new ProductRevisionChanged(productId, revision.Id, RevisionStatuses.Draft, actor, null));
        return revision;
    }

    /// <summary>Ghi giá mới của một biến thể (ghi đè giá đã ghi cho biến thể đó).</summary>
    /// <param name="product">Sản phẩm (để kiểm biến thể).</param>
    /// <param name="variantId">Biến thể.</param>
    /// <param name="price">Giá, 1..<see cref="Product.MaxPrice"/>.</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.RevisionLocked"/>, <see cref="ProductErrors.PriceInvalid"/> hoặc <see cref="ProductErrors.VariantNotFound"/>.</returns>
    public Result StagePrice(Product product, Guid variantId, long price)
    {
        if (Locked)
            return ProductErrors.RevisionLocked;
        if (price is < 1 or > Product.MaxPrice)
            return ProductErrors.PriceInvalid;
        if (product.Variants.All(v => v.Id != variantId))
            return ProductErrors.VariantNotFound;
        Prices = [.. Prices.Where(p => p.VariantId != variantId), new PriceChange(variantId, price)];
        Status = RevisionStatuses.Draft;
        return Result.Success();
    }

    /// <summary>Ghi bộ thông tin sử dụng/tuyên bố mới (thay bộ đã ghi).</summary>
    /// <param name="usage">Thông tin sử dụng.</param>
    /// <param name="claims">Tuyên bố (tệp căn cứ đã được lệnh ứng dụng kiểm).</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.RevisionLocked"/> hoặc lỗi của <see cref="Product.ValidateSafety"/>.</returns>
    public Result StageSafety(IReadOnlyCollection<LocalizedText> usage, IReadOnlyCollection<SafetyClaimInput> claims)
    {
        if (Locked)
            return ProductErrors.RevisionLocked;
        var valid = Product.ValidateSafety(usage, claims);
        if (valid.IsFailure)
            return valid.Error;
        Safety = new SafetyChange(valid.Value.Usage, valid.Value.Claims);
        Status = RevisionStatuses.Draft;
        return Result.Success();
    }

    /// <summary>Gửi duyệt (draft/rejected → in_review).</summary>
    /// <param name="actor">Người gửi.</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.RevisionTransitionInvalid"/> khi không ở draft/rejected hoặc bản sửa trống.</returns>
    public Result Submit(string actor)
    {
        if (Status is not (RevisionStatuses.Draft or RevisionStatuses.Rejected) || (Prices.Count == 0 && Safety is null))
            return ProductErrors.RevisionTransitionInvalid;
        (Status, SubmittedBy) = (RevisionStatuses.InReview, actor);
        Raise(new ProductRevisionChanged(ProductId, Id, Status, actor, null));
        return Result.Success();
    }

    /// <summary>Duyệt: áp giá/thông tin an toàn vào <paramref name="product"/>. Người duyệt khác người gửi.</summary>
    /// <param name="product">Sản phẩm của bản sửa.</param>
    /// <param name="actor">Người duyệt.</param>
    /// <param name="now">Thời điểm.</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.RevisionTransitionInvalid"/>, <see cref="SeparationOfDuties.SameActor"/> hoặc lỗi áp vào sản phẩm
    /// (xem <see cref="Product.SetVariantPrice"/>, <see cref="Product.SetSafety"/>); lỗi thì phải bỏ giao dịch.</returns>
    public Result Approve(Product product, string actor, DateTimeOffset now)
    {
        if (Status != RevisionStatuses.InReview || product.Id != ProductId)
            return ProductErrors.RevisionTransitionInvalid;
        var separated = SeparationOfDuties.Ensure(SubmittedBy, actor);
        if (separated.IsFailure)
            return separated;
        foreach (var change in Prices)
            if (product.SetVariantPrice(change.VariantId, change.Price, CreatedBy, now) is { IsFailure: true } failed)
                return failed;
        if (Safety is { } safety && product.SetSafety([.. safety.Usage], [.. safety.Claims], now) is { IsFailure: true } rejected)
            return rejected;
        Status = RevisionStatuses.Applied;
        Raise(new ProductRevisionChanged(ProductId, Id, Status, actor, null));
        return Result.Success();
    }

    /// <summary>Từ chối (in_review → rejected) kèm lý do; người từ chối khác người gửi.</summary>
    /// <param name="actor">Người từ chối.</param>
    /// <param name="reason">Lý do, 1..<see cref="Product.ReasonMaxLength"/> ký tự.</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.RevisionTransitionInvalid"/>, <see cref="ProductErrors.ReasonRequired"/> hoặc <see cref="SeparationOfDuties.SameActor"/>.</returns>
    public Result Reject(string actor, string? reason)
    {
        if (Status != RevisionStatuses.InReview)
            return ProductErrors.RevisionTransitionInvalid;
        reason = string.IsNullOrWhiteSpace(reason) ? null : reason.Trim();
        if (reason is null || reason.Length > Product.ReasonMaxLength)
            return ProductErrors.ReasonRequired;
        var separated = SeparationOfDuties.Ensure(SubmittedBy, actor);
        if (separated.IsFailure)
            return separated;
        (Status, RejectReason) = (RevisionStatuses.Rejected, reason);
        Raise(new ProductRevisionChanged(ProductId, Id, Status, actor, reason));
        return Result.Success();
    }

    bool Locked => Status is RevisionStatuses.InReview or RevisionStatuses.Applied;
}
