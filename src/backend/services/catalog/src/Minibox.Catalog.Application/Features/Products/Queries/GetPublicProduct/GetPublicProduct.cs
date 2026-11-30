using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetPublicProduct;

/// <summary>Biến thể đang hoạt động trên trang shop (không có khoá ảnh <c>catalog-files</c>, giá vốn, phương thức cung cấp).</summary>
/// <param name="Id">Biến thể.</param>
/// <param name="Sku">SKU.</param>
/// <param name="Options">Tổ hợp thuộc tính tạo biến thể.</param>
/// <param name="Price">Giá bán hiện hành (VND); <c>null</c> = chưa đặt giá.</param>
public sealed record PublicVariantView(Guid Id, string Sku, VariantOptionDto[] Options, long? Price);

/// <summary>Ảnh công khai (media của <c>content</c>) với alt theo locale.</summary>
/// <param name="MediaId">Media.</param>
/// <param name="VariantId">Biến thể gắn ảnh; <c>null</c> = ảnh chung.</param>
/// <param name="Alt">Alt theo chuỗi fallback của locale.</param>
public sealed record PublicMediaView(Guid MediaId, Guid? VariantId, string? Alt);

/// <summary>Slug của sản phẩm ở một locale (dựng <c>hreflang</c>).</summary>
/// <param name="Locale">Locale.</param>
/// <param name="Slug">Slug.</param>
public sealed record LocaleSlugView(string Locale, string Slug);

/// <summary>Chi tiết sản phẩm <c>published</c> cho shop; chỉ trường hiển thị.</summary>
/// <param name="Id">Sản phẩm.</param>
/// <param name="Locale">Locale của bản dịch đang hiển thị; khác locale yêu cầu là fallback (trang đặt <c>noindex</c>).</param>
/// <param name="Name">Tên.</param>
/// <param name="Description">Mô tả (nguyên văn, shop phải escape).</param>
/// <param name="Slug">Slug theo <paramref name="Locale"/>; khác slug trong URL thì shop chuyển về slug này.</param>
/// <param name="SeoTitle">Tiêu đề SEO.</param>
/// <param name="SeoDescription">Mô tả SEO.</param>
/// <param name="CategoryId">Danh mục.</param>
/// <param name="TaxonIds">Bộ sưu tập và thẻ.</param>
/// <param name="Attributes">Giá trị thuộc tính mô tả theo thứ tự trong nhóm.</param>
/// <param name="Variants">Biến thể đang hoạt động.</param>
/// <param name="Media">Ảnh công khai theo thứ tự hiển thị.</param>
/// <param name="Alternates">Slug ở mọi locale có bản dịch.</param>
public sealed record PublicProductView(Guid Id, string Locale, string Name, string? Description, string Slug, string? SeoTitle, string? SeoDescription,
    Guid CategoryId, Guid[] TaxonIds, ProductAttributeDto[] Attributes, PublicVariantView[] Variants, PublicMediaView[] Media, LocaleSlugView[] Alternates);

/// <summary>Truy vấn công khai chi tiết sản phẩm theo slug và locale (không cần đăng nhập).</summary>
/// <param name="Slug">Slug hiện hành ở một locale thuộc chuỗi fallback.</param>
/// <param name="Locale">Locale của request.</param>
public sealed record GetPublicProduct(string Slug, string Locale) : IQuery<PublicProductView>;

/// <summary>Kiểm slug và locale.</summary>
public sealed class GetPublicProductValidator : AbstractValidator<GetPublicProduct>
{
    /// <summary>Khai báo luật: slug 1..<see cref="Product.SlugMaxLength"/>, locale dạng BCP 47.</summary>
    public GetPublicProductValidator()
    {
        RuleFor(x => x.Slug).NotEmpty().MaximumLength(Product.SlugMaxLength);
        RuleFor(x => x.Locale).NotEmpty().MaximumLength(35).Matches(@"^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*\z");
    }
}

/// <summary>Tìm sản phẩm <c>published</c> theo slug rồi chiếu ra DTO công khai, chọn bản dịch theo chuỗi fallback.</summary>
/// <param name="locales">Bản sao locale.</param>
/// <param name="products">Port đọc sản phẩm.</param>
/// <param name="media">Port đọc ảnh.</param>
public sealed class GetPublicProductHandler(ILocaleReplica locales, IProductReadService products, IProductMediaReadService media)
    : IQueryHandler<GetPublicProduct, PublicProductView>
{
    /// <inheritdoc/>
    /// <returns>Chi tiết; lỗi <see cref="ProductErrors.NotFound"/> khi không có slug hoặc sản phẩm chưa <c>published</c>.</returns>
    public async ValueTask<Result<PublicProductView>> Handle(GetPublicProduct query, CancellationToken cancellationToken)
    {
        var chain = await locales.ChainAsync(query.Locale, cancellationToken);
        if (await products.FindPublishedBySlugAsync(query.Slug, chain, cancellationToken) is not { } id
            || await products.GetAsync(id, cancellationToken) is not { } p)
            return ProductErrors.NotFound;
        if (!LocaleChain.PickPerKey(p.Translations, _ => 0, t => t.Locale, chain).TryGetValue(0, out var t))
            return ProductErrors.NotFound;
        var gallery = await media.GetAsync(id, cancellationToken);
        string? Alt(IEnumerable<LocalizedTextDto> texts) =>
            LocaleChain.PickPerKey(texts, _ => 0, a => a.Locale, chain).TryGetValue(0, out var a) ? a.Text : null;
        return new PublicProductView(p.Id, t.Locale, t.Name, t.Description, t.Slug, t.SeoTitle, t.SeoDescription, p.CategoryId, p.TaxonIds, p.Attributes,
            p.Variants.Where(v => v.Active).Select(v => new PublicVariantView(v.Id, v.Sku, v.Options, v.Price)).ToArray(),
            (gallery?.Media ?? []).Select(m => new PublicMediaView(m.MediaId, m.VariantId, Alt(m.Alt))).ToArray(),
            p.Translations.Select(x => new LocaleSlugView(x.Locale, x.Slug)).ToArray());
    }
}
