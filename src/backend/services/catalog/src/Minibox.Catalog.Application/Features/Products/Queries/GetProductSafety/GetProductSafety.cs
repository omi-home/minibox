using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetProductSafety;

/// <summary>Truy vấn hồ sơ an toàn (mọi locale) cho trang quản trị; cần quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
/// <param name="ProductId">Sản phẩm.</param>
public sealed record GetProductSafety(Guid ProductId) : IQuery<ProductSafetyAdminView>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.ProductManage;
}

/// <summary>Đọc qua <see cref="IProductSafetyReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetProductSafetyHandler(IProductSafetyReadService reader) : IQueryHandler<GetProductSafety, ProductSafetyAdminView>
{
    /// <inheritdoc/>
    /// <returns>Hồ sơ; lỗi <see cref="ProductErrors.NotFound"/>.</returns>
    public async ValueTask<Result<ProductSafetyAdminView>> Handle(GetProductSafety query, CancellationToken cancellationToken) =>
        await reader.GetAsync(query.ProductId, false, cancellationToken) is { } view ? view : ProductErrors.NotFound;
}

/// <summary>Tuyên bố an toàn trên trang shop (không lộ tệp căn cứ).</summary>
/// <param name="Kind">Loại: <c>aquatic_safety</c> hoặc <c>material</c>.</param>
/// <param name="Statement">Nội dung theo locale (fallback).</param>
public sealed record SafetyClaimView(string Kind, string Statement);

/// <summary>Cảnh báo và thông tin an toàn của sản phẩm trên trang shop, theo locale với fallback (thiếu hết dùng <c>vi</c>).</summary>
/// <param name="Warning">Cảnh báo chung của nhóm; <c>null</c> = không có.</param>
/// <param name="Usage">Thông tin sử dụng/an toàn; <c>null</c> = không có.</param>
/// <param name="Claims">Tuyên bố theo thứ tự hiển thị.</param>
public sealed record ProductSafetyView(string? Warning, string? Usage, SafetyClaimView[] Claims);

/// <summary>Truy vấn công khai cảnh báo/thông tin an toàn của sản phẩm đã xuất bản (không cần đăng nhập).</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Locale">Locale của request.</param>
public sealed record GetPublicProductSafety(Guid ProductId, string Locale) : IQuery<ProductSafetyView>;

/// <summary>Kiểm locale.</summary>
public sealed class GetPublicProductSafetyValidator : AbstractValidator<GetPublicProductSafety>
{
    /// <summary>Khai báo luật: locale không rỗng, tối đa 35 ký tự, dạng BCP 47.</summary>
    public GetPublicProductSafetyValidator() =>
        RuleFor(x => x.Locale).NotEmpty().MaximumLength(35).Matches(@"^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*\z");
}

/// <summary>Đọc hồ sơ của sản phẩm <c>published</c>, chọn bản dịch tốt nhất theo chuỗi fallback của locale.</summary>
/// <param name="locales">Bản sao locale.</param>
/// <param name="reader">Port đọc.</param>
public sealed class GetPublicProductSafetyHandler(ILocaleReplica locales, IProductSafetyReadService reader) : IQueryHandler<GetPublicProductSafety, ProductSafetyView>
{
    /// <inheritdoc/>
    /// <returns>Cảnh báo theo locale; lỗi <see cref="ProductErrors.NotFound"/> khi không có hoặc chưa xuất bản.</returns>
    public async ValueTask<Result<ProductSafetyView>> Handle(GetPublicProductSafety query, CancellationToken cancellationToken)
    {
        if (await reader.GetAsync(query.ProductId, true, cancellationToken) is not { } safety)
            return ProductErrors.NotFound;
        var chain = await locales.ChainAsync(query.Locale, cancellationToken);
        string? Pick(IEnumerable<LocalizedTextDto> texts) =>
            LocaleChain.PickPerKey(texts, _ => 0, t => t.Locale, chain).TryGetValue(0, out var best) ? best.Text : null;
        return new ProductSafetyView(Pick(safety.Warnings), Pick(safety.Usage),
            safety.Claims.Select(c => new SafetyClaimView(c.Kind, Pick(c.Statements)!)).ToArray()); // tuyên bố luôn có bản vi
    }
}
