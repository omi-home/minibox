using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.ProductRevisions;

/// <summary>Lệnh gửi duyệt bản sửa đang mở của sản phẩm; cần quyền <see cref="CatalogPermissions.ProductSubmit"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Version">Phiên bản bản sửa lúc tải.</param>
public sealed record SubmitProductRevision(Guid ProductId, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductSubmit;
}

/// <summary>Gửi duyệt qua <see cref="Domain.Aggregates.Products.ProductRevision.Submit"/>.</summary>
/// <param name="revisions">Repository bản sửa.</param>
/// <param name="user">Người gọi.</param>
public sealed class SubmitProductRevisionHandler(IProductRevisionRepository revisions, ICurrentUser user) : ICommandHandler<SubmitProductRevision>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.RevisionNotFound"/>, <see cref="ProductErrors.RevisionTransitionInvalid"/>, xung đột phiên bản
    /// hoặc <see cref="ErrorType.Unauthorized"/> khi không xác định được người gọi.</returns>
    public async ValueTask<Result> Handle(SubmitProductRevision command, CancellationToken cancellationToken)
    {
        if (string.IsNullOrEmpty(user.UserId))
            return Error.Unauthorized("Product.ActorUnknown", "Không xác định được người thực hiện.");
        if (await revisions.GetOpenAsync(command.ProductId, cancellationToken) is not { } revision)
            return ProductErrors.RevisionNotFound;
        var submitted = revision.Submit(user.UserId);
        return submitted.IsFailure ? submitted : await revisions.UpdateAsync(revision, command.Version, cancellationToken);
    }
}

/// <summary>Hành động duyệt bản sửa.</summary>
public static class RevisionActions
{
    /// <summary>Duyệt và áp vào sản phẩm.</summary>
    public const string Approve = "approve";

    /// <summary>Từ chối kèm lý do.</summary>
    public const string Reject = "reject";
}

/// <summary>Lệnh của người duyệt bản sửa; cần quyền <see cref="CatalogPermissions.ProductApprove"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Action"><see cref="RevisionActions.Approve"/> hoặc <see cref="RevisionActions.Reject"/>.</param>
/// <param name="Reason">Lý do (bắt buộc khi từ chối).</param>
/// <param name="Version">Phiên bản bản sửa lúc tải.</param>
public sealed record ReviewProductRevision(Guid ProductId, string Action, string? Reason, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductApprove;
}

/// <summary>Kiểm hành động trước khi mở transaction.</summary>
public sealed class ReviewProductRevisionValidator : AbstractValidator<ReviewProductRevision>
{
    /// <summary>Khai báo luật: hành động là approve/reject; lý do tối đa <see cref="Product.ReasonMaxLength"/> ký tự.</summary>
    public ReviewProductRevisionValidator()
    {
        RuleFor(x => x.Action).Must(a => a is RevisionActions.Approve or RevisionActions.Reject).WithMessage("Hành động phải là approve hoặc reject.");
        RuleFor(x => x.Reason).MaximumLength(Product.ReasonMaxLength);
    }
}

/// <summary>Duyệt (áp giá/thông tin an toàn vào sản phẩm, kiểm nhóm vẫn đủ thông tin an toàn) hoặc từ chối bản sửa; người duyệt khác người gửi.</summary>
/// <param name="revisions">Repository bản sửa.</param>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="types">Repository nhóm sản phẩm.</param>
/// <param name="user">Người gọi.</param>
/// <param name="clock">Đồng hồ.</param>
public sealed class ReviewProductRevisionHandler(IProductRevisionRepository revisions, IProductRepository products, IProductTypeRepository types,
    ICurrentUser user, TimeProvider clock) : ICommandHandler<ReviewProductRevision>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.RevisionNotFound"/>, <see cref="ProductErrors.RevisionTransitionInvalid"/>,
    /// <see cref="ProductErrors.ReasonRequired"/>, <see cref="ProductErrors.SafetyInfoMissing"/>, tách nhiệm vụ, xung đột phiên bản
    /// hoặc <see cref="ErrorType.Unauthorized"/> khi không xác định được người gọi.</returns>
    public async ValueTask<Result> Handle(ReviewProductRevision command, CancellationToken cancellationToken)
    {
        if (string.IsNullOrEmpty(user.UserId))
            return Error.Unauthorized("Product.ActorUnknown", "Không xác định được người thực hiện.");
        if (await revisions.GetOpenAsync(command.ProductId, cancellationToken) is not { } revision)
            return ProductErrors.RevisionNotFound;
        if (command.Action == RevisionActions.Reject)
        {
            var rejected = revision.Reject(user.UserId, command.Reason);
            return rejected.IsFailure ? rejected : await revisions.UpdateAsync(revision, command.Version, cancellationToken);
        }
        if (await products.GetAsync(command.ProductId, cancellationToken) is not { } product)
            return ProductErrors.NotFound;
        var approved = revision.Approve(product, user.UserId, clock.GetUtcNow());
        if (approved.IsFailure)
            return approved;
        if (await types.GetAsync(product.ProductTypeId, cancellationToken) is { } type && product.MissingSafetyInfo(type))
            return ProductErrors.SafetyInfoMissing;
        var saved = await revisions.UpdateAsync(revision, command.Version, cancellationToken);
        return saved.IsFailure ? saved : await products.UpdateAsync(product, product.Version, cancellationToken);
    }
}
