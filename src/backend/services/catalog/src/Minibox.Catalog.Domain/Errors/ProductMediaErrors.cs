using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Domain.Errors;

/// <summary>Lỗi nghiệp vụ của <see cref="ProductGallery"/>; mã ổn định cho client và ProblemDetails.</summary>
public static class ProductMediaErrors
{
    /// <summary>Thiếu id media, alt sai (locale, độ dài, thiếu <c>vi</c>) hoặc quá nhiều mục.</summary>
    public static readonly Error MediaInvalid = Error.Validation("ProductMedia.MediaInvalid",
        $"Media không hợp lệ: cần id ảnh, tối đa {ProductGallery.MaxItems} mục, alt theo locale có 'vi' và tối đa {ProductGallery.AltMaxLength} ký tự.");

    /// <summary>Mã băm asset xem trước không phải SHA-256 hex thường.</summary>
    public static readonly Error PreviewInvalid = Error.Validation("ProductMedia.PreviewInvalid",
        $"Asset xem trước cần SHA-256 hex thường 64 ký tự, tối đa {ProductGallery.MaxItems} mục; không nhận key hay đường dẫn.");

    /// <summary>Biến thể không thuộc sản phẩm.</summary>
    public static readonly Error VariantNotInProduct = Error.Validation("ProductMedia.VariantNotInProduct", "Biến thể không thuộc sản phẩm.");
}
