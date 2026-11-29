using FluentValidation;
using ISender = Mediator.ISender;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using ReviewProductCommand = Minibox.Catalog.Application.Features.Products.Commands.ReviewProduct.ReviewProduct;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Application.Features.Products.Commands.ReviewProducts;

/// <summary>Một sản phẩm trong lô duyệt.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record ReviewItem(Guid ProductId, long Version);

/// <summary>Kết quả duyệt của một sản phẩm trong lô.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Succeeded"><c>true</c> nếu đã chuyển trạng thái.</param>
/// <param name="Code">Mã lỗi ổn định khi thất bại (ví dụ <c>Product.SubmissionIncomplete</c>); <c>null</c> khi thành công.</param>
/// <param name="Message">Mô tả lỗi.</param>
/// <param name="Details">Mã chi tiết (mục còn thiếu) nếu có.</param>
public sealed record ReviewItemResult(Guid ProductId, bool Succeeded, string? Code, string? Message, IReadOnlyList<string>? Details);

/// <summary>Số sản phẩm tối đa trong một lô.</summary>
public static class ReviewBatch
{
    /// <summary>Giới hạn một lô.</summary>
    public const int MaxItems = 100;

    /// <summary>Mã lỗi khi một sản phẩm gặp lỗi không lường trước (các sản phẩm khác vẫn được xử lý).</summary>
    public const string ItemFailedCode = "Product.BatchItemFailed";
}

/// <summary>Duyệt/từ chối/tạm dừng/mở lại/lưu trữ nhiều sản phẩm cùng một hành động; cần quyền <see cref="CatalogPermissions.ProductApprove"/>.</summary>
/// <param name="Action">Một trong <see cref="ProductActions.Review"/>.</param>
/// <param name="Reason">Lý do (bắt buộc khi từ chối/tạm dừng), dùng chung cho cả lô.</param>
/// <param name="Items">Sản phẩm trong lô, tối đa <see cref="ReviewBatch.MaxItems"/>, không lặp.</param>
/// <remarks>Là <see cref="IQuery{TValue}"/> có chủ đích: pipeline không bọc cả lô trong một transaction, mỗi sản phẩm chạy <see cref="ReviewProductCommand"/> riêng
/// (transaction, audit, lịch sử trạng thái riêng) nên một sản phẩm lỗi không rollback các sản phẩm khác.</remarks>
public sealed record ReviewProducts(string Action, string? Reason, ReviewItem[] Items) : IQuery<ReviewItemResult[]>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductApprove;
}

/// <summary>Kiểm dữ liệu vào trước khi xử lý lô.</summary>
public sealed class ReviewProductsValidator : AbstractValidator<ReviewProducts>
{
    /// <summary>Khai báo luật: hành động hợp lệ, lý do ngắn, lô 1..<see cref="ReviewBatch.MaxItems"/> sản phẩm không lặp.</summary>
    public ReviewProductsValidator()
    {
        RuleFor(x => x.Action).Must(a => ProductActions.Review.Contains(a)).WithMessage($"Hành động phải là: {string.Join(", ", ProductActions.Review)}.");
        RuleFor(x => x.Reason).MaximumLength(Product.ReasonMaxLength);
        RuleFor(x => x.Items).NotNull().Must(i => i is { Length: > 0 and <= ReviewBatch.MaxItems } && i.All(x => x is not null) && i.Select(x => x.ProductId).Distinct().Count() == i.Length)
            .WithMessage($"Lô gồm 1..{ReviewBatch.MaxItems} sản phẩm, không lặp.");
    }
}

/// <summary>Chạy lần lượt <see cref="ReviewProductCommand"/> cho từng sản phẩm và gom kết quả.</summary>
/// <param name="sender">Gửi từng lệnh qua đủ pipeline (kiểm quyền, transaction riêng).</param>
public sealed class ReviewProductsHandler(ISender sender) : IQueryHandler<ReviewProducts, ReviewItemResult[]>
{
    /// <inheritdoc/>
    /// <returns>Luôn thành công với một kết quả cho mỗi sản phẩm theo thứ tự đầu vào; lỗi từng sản phẩm nằm trong kết quả của nó.</returns>
    public async ValueTask<Result<ReviewItemResult[]>> Handle(ReviewProducts query, CancellationToken cancellationToken)
    {
        var results = new List<ReviewItemResult>(query.Items.Length);
        foreach (var item in query.Items)
        {
            try
            {
                var result = await sender.Send(new ReviewProductCommand(item.ProductId, query.Action, query.Reason, item.Version), cancellationToken);
                results.Add(result.IsSuccess
                    ? new ReviewItemResult(item.ProductId, true, null, null, null)
                    : new ReviewItemResult(item.ProductId, false, result.Error.Code, result.Error.Message, result.Error.Details));
            }
            catch (Exception e) when (e is not OperationCanceledException)
            {
                results.Add(new ReviewItemResult(item.ProductId, false, ReviewBatch.ItemFailedCode, "Không xử lý được sản phẩm này; thử lại riêng.", null));
            }
        }
        return results.ToArray();
    }
}
