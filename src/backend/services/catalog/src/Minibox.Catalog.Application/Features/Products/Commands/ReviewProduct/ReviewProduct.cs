using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.ReviewProduct;

/// <summary>Lệnh của người duyệt: duyệt, từ chối, tạm dừng, mở bán lại hoặc lưu trữ sản phẩm; cần quyền <see cref="CatalogPermissions.ProductApprove"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Action">Một trong <see cref="ProductActions.Review"/>.</param>
/// <param name="Reason">Lý do (bắt buộc khi từ chối/tạm dừng).</param>
/// <param name="Version">Phiên bản lúc tải.</param>
public sealed record ReviewProduct(Guid ProductId, string Action, string? Reason, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductApprove;
}

/// <summary>Kiểm dữ liệu vào trước khi mở transaction.</summary>
public sealed class ReviewProductValidator : AbstractValidator<ReviewProduct>
{
    /// <summary>Khai báo luật: hành động thuộc <see cref="ProductActions.Review"/>; lý do tối đa <see cref="Product.ReasonMaxLength"/> ký tự.</summary>
    public ReviewProductValidator()
    {
        RuleFor(x => x.Action).Must(a => ProductActions.Review.Contains(a)).WithMessage($"Hành động phải là: {string.Join(", ", ProductActions.Review)}.");
        RuleFor(x => x.Reason).MaximumLength(Product.ReasonMaxLength);
    }
}

/// <summary>Chuyển trạng thái qua <see cref="Product.Transition"/>; người duyệt lấy từ access token, khác người gửi.</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="checks">Kiểm điều kiện xuất bản (chạy lại khi duyệt/mở bán lại).</param>
/// <param name="user">Người gọi.</param>
/// <param name="clock">Đồng hồ.</param>
public sealed class ReviewProductHandler(IProductRepository products, PublishChecks checks, ICurrentUser user, TimeProvider clock) : ICommandHandler<ReviewProduct>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, lỗi của <see cref="Product.Transition"/>, xung đột phiên bản
    /// hoặc <see cref="ErrorType.Unauthorized"/> khi không xác định được người gọi.</returns>
    public ValueTask<Result> Handle(ReviewProduct command, CancellationToken cancellationToken) =>
        ProductTransitions.ApplyAsync(products, user, clock, command.ProductId, command.Action, command.Reason, command.Version, cancellationToken,
            p => command.Action is ProductActions.Approve or ProductActions.Resume ? checks.CheckAsync(p, command.Action, cancellationToken) : ValueTask.FromResult(Result.Success()));
}
