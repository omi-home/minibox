using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.ProductTypes.Commands.SetProductTypeSafety;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Aggregates.Uploads;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Commands.SetProductSafety;

/// <summary>Lệnh đặt thông tin sử dụng/an toàn và tuyên bố an toàn của sản phẩm (thay hết bộ cũ); cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Usage">Thông tin sử dụng theo locale, có <c>vi</c> nếu không rỗng.</param>
/// <param name="Claims">Tuyên bố; mỗi tuyên bố gắn một tệp căn cứ đã tải lên (mục đích <c>evidence</c>) và đạt kiểm.</param>
/// <param name="Version">Phiên bản lúc tải.</param>
public sealed record SetProductSafety(Guid ProductId, LocalizedTextDto[] Usage, SafetyClaimDto[] Claims, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Chặn payload phình trước khi mở transaction (chi tiết do aggregate kiểm).</summary>
public sealed class SetProductSafetyValidator : AbstractValidator<SetProductSafety>
{
    /// <summary>Khai báo luật: tối đa 50 bản dịch thông tin sử dụng, <see cref="Product.MaxClaims"/> tuyên bố, mỗi tuyên bố 50 bản dịch.</summary>
    public SetProductSafetyValidator()
    {
        RuleFor(x => x.Usage).Must(u => u is null || u.Length <= 50);
        RuleFor(x => x.Claims).Must(c => c is null || c.Length <= Product.MaxClaims);
        RuleForEach(x => x.Claims).Must(c => c?.Statements is null || c.Statements.Length <= 50);
    }
}

/// <summary>Kiểm tệp căn cứ (có, đúng mục đích, đã <c>ready</c>) rồi đặt qua <see cref="Product.SetSafety"/>.</summary>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="uploads">Repository upload.</param>
/// <param name="staging">Ghi vào bản sửa khi sản phẩm đang bán.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class SetProductSafetyHandler(IProductRepository products, IFileUploadRepository uploads, RevisionStaging staging, TimeProvider time) : ICommandHandler<SetProductSafety>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.NotFound"/>, <see cref="ProductErrors.ClaimEvidenceMissing"/> (tệp căn cứ không có,
    /// không phải mục đích <c>evidence</c> hoặc chưa đạt kiểm), lỗi của <see cref="Product.SetSafety"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(SetProductSafety command, CancellationToken cancellationToken)
    {
        if (await products.GetAsync(command.ProductId, cancellationToken) is not { } product)
            return ProductErrors.NotFound;
        var claims = (command.Claims ?? []).Select(c => c is null ? null! :
            new SafetyClaimInput(c.Kind, c.EvidenceUploadId, SetProductTypeSafetyHandler.ToDomain(c.Statements))).ToArray();
        foreach (var evidence in claims.Where(c => c is not null && c.EvidenceUploadId != Guid.Empty).Select(c => c.EvidenceUploadId).Distinct())
            if (await uploads.GetAsync(evidence, cancellationToken) is not { Purpose: UploadPurposes.Evidence, Status: UploadStatuses.Ready })
                return ProductErrors.ClaimEvidenceMissing;
        if (RevisionStaging.Required(product)) // bản đang bán giữ nguyên tới khi bản sửa được duyệt
        {
            var usage = SetProductTypeSafetyHandler.ToDomain(command.Usage);
            return await staging.StageAsync(product, r => r.StageSafety(usage, claims), cancellationToken);
        }
        var set = product.SetSafety(SetProductTypeSafetyHandler.ToDomain(command.Usage), claims, time.GetUtcNow());
        return set.IsFailure ? set : await products.UpdateAsync(product, command.Version, cancellationToken);
    }
}
