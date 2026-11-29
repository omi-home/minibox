using FluentValidation;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Application.Features.Products;

/// <summary>Bản dịch của sản phẩm ở một locale, dùng cho request/response (Api không dùng kiểu Domain).</summary>
/// <param name="Locale">Mã BCP 47.</param>
/// <param name="Name">Tên hiển thị.</param>
/// <param name="Description">Mô tả.</param>
/// <param name="Slug">Slug theo ngôn ngữ.</param>
/// <param name="SeoTitle">Tiêu đề SEO.</param>
/// <param name="SeoDescription">Mô tả SEO.</param>
public sealed record ProductTranslationDto(string Locale, string Name, string? Description, string Slug, string? SeoTitle, string? SeoDescription)
{
    /// <summary>Chuyển sang đầu vào của aggregate.</summary>
    /// <param name="items">Bản dịch nhận từ client; <c>null</c> coi như rỗng.</param>
    /// <returns>Bản dịch cho <see cref="Product"/>.</returns>
    public static ProductText[] ToDomain(IEnumerable<ProductTranslationDto>? items) =>
        items?.Select(t => t is null ? null! : new ProductText(t.Locale, t.Name, t.Description, t.Slug, t.SeoTitle, t.SeoDescription)).ToArray() ?? [];

    /// <summary>Lấy bản dịch hiện hành (đã chuẩn hoá) của sản phẩm.</summary>
    /// <param name="product">Sản phẩm.</param>
    /// <returns>Bản dịch dạng đầu vào aggregate, để kiểm slug trùng.</returns>
    public static ProductText[] Current(Product product) =>
        product.Translations.Select(t => new ProductText(t.Locale, t.Name, t.Description, t.Slug, t.SeoTitle, t.SeoDescription)).ToArray();
}

/// <summary>Giá trị của một thuộc tính mô tả.</summary>
/// <param name="Code">Mã thuộc tính trong nhóm của sản phẩm.</param>
/// <param name="Values">Giá trị (một phần tử, trừ <c>multi_select</c>); number dạng invariant, boolean <c>true</c>/<c>false</c>, select là mã giá trị cho phép.</param>
public sealed record ProductAttributeDto(string Code, string[] Values)
{
    /// <summary>Chuyển sang đầu vào của aggregate.</summary>
    /// <param name="items">Giá trị nhận từ client; <c>null</c> coi như rỗng.</param>
    /// <returns>Giá trị cho <see cref="Product"/>.</returns>
    public static AttributeValueInput[] ToDomain(IEnumerable<ProductAttributeDto>? items) =>
        items?.Select(a => a is null ? null! : new AttributeValueInput(a.Code, a.Values ?? [])).ToArray() ?? [];
}

/// <summary>Giá trị chọn cho một thuộc tính tạo biến thể.</summary>
/// <param name="Code">Mã thuộc tính tạo biến thể.</param>
/// <param name="Value">Mã giá trị cho phép.</param>
public sealed record VariantOptionDto(string Code, string Value)
{
    /// <summary>Chuyển sang đầu vào của aggregate.</summary>
    /// <param name="items">Tổ hợp nhận từ client; <c>null</c> coi như rỗng.</param>
    /// <returns>Tổ hợp cho <see cref="Product.AddVariant"/>.</returns>
    public static VariantOptionInput[] ToDomain(IEnumerable<VariantOptionDto>? items) =>
        items?.Select(o => o is null ? null! : new VariantOptionInput(o.Code, o.Value)).ToArray() ?? [];
}

/// <summary>Dữ liệu riêng sửa được của biến thể.</summary>
/// <param name="TrackingMode">Chế độ theo dõi: <c>sku</c>, <c>lot</c> hoặc <c>serial</c>.</param>
/// <param name="SupplyMethod">Phương thức cung cấp (bắt buộc): <c>stock_only</c>, <c>made_to_order</c> hoặc <c>stock_then_make</c>.
/// Kiểu nullable chỉ để OpenAPI không phá vỡ client cũ; thiếu thì aggregate trả 400 <c>Product.VariantDataInvalid</c>.</param>
/// <param name="WeightGrams">Khối lượng (gram, &gt; 0).</param>
/// <param name="LengthMm">Dài (mm, &gt; 0).</param>
/// <param name="WidthMm">Rộng (mm, &gt; 0).</param>
/// <param name="HeightMm">Cao (mm, &gt; 0).</param>
/// <param name="Images">Khoá object ảnh trong bucket <c>catalog-files</c> theo thứ tự hiển thị.</param>
public sealed record VariantDataDto(string TrackingMode, int? WeightGrams, int? LengthMm, int? WidthMm, int? HeightMm, string[] Images, string? SupplyMethod = null)
{
    /// <summary>Chuyển sang đầu vào của aggregate.</summary>
    /// <returns>Dữ liệu cho <see cref="Product.AddVariant"/>/<see cref="Product.UpdateVariant"/>.</returns>
    public VariantData ToDomain() => new(TrackingMode, SupplyMethod!, WeightGrams, LengthMm, WidthMm, HeightMm, Images ?? []);
}

/// <summary>Biến thể của sản phẩm cho trang quản trị.</summary>
/// <param name="Id">Id biến thể.</param>
/// <param name="Sku">SKU.</param>
/// <param name="Options">Tổ hợp theo thứ tự thuộc tính trong nhóm.</param>
/// <param name="Active">Đang bán được; <c>false</c> = đã vô hiệu.</param>
/// <param name="Data">Dữ liệu riêng.</param>
/// <param name="Price">Giá bán hiện hành (VND); <c>null</c> = chưa đặt giá.</param>
public sealed record ProductVariantDto(Guid Id, string Sku, VariantOptionDto[] Options, bool Active, VariantDataDto Data, long? Price = null);

/// <summary>Luật chung cho dữ liệu vào của lệnh sản phẩm (chặn payload phình; chi tiết do aggregate kiểm).</summary>
public static class ProductRules
{
    /// <summary>Số bản dịch tối đa.</summary>
    public const int MaxTranslations = 50;

    /// <summary>Số thuộc tính tối đa mỗi request.</summary>
    public const int MaxAttributes = 100;

    /// <summary>Số giá trị tối đa mỗi thuộc tính.</summary>
    public const int MaxValues = 200;

    /// <summary>Thêm luật: có 1..<see cref="MaxTranslations"/> bản dịch.</summary>
    /// <typeparam name="T">Kiểu lệnh.</typeparam>
    /// <param name="rule">Luật trên trường bản dịch.</param>
    /// <returns>Luật để nối tiếp.</returns>
    public static IRuleBuilderOptions<T, ProductTranslationDto[]> Translations<T>(this IRuleBuilder<T, ProductTranslationDto[]> rule) =>
        rule.NotEmpty().Must(x => x.Length <= MaxTranslations).WithMessage($"Tối đa {MaxTranslations} bản dịch.");

    /// <summary>Thêm luật: tối đa <see cref="MaxAttributes"/> thuộc tính, mỗi thuộc tính tối đa <see cref="MaxValues"/> giá trị.</summary>
    /// <typeparam name="T">Kiểu lệnh.</typeparam>
    /// <param name="rule">Luật trên trường thuộc tính.</param>
    /// <returns>Luật để nối tiếp.</returns>
    public static IRuleBuilderOptions<T, ProductAttributeDto[]> Attributes<T>(this IRuleBuilder<T, ProductAttributeDto[]> rule) =>
        rule.NotNull().Must(x => x.Length <= MaxAttributes && x.All(a => a is null || (a.Values?.Length ?? 0) <= MaxValues))
            .WithMessage($"Tối đa {MaxAttributes} thuộc tính, {MaxValues} giá trị mỗi thuộc tính.");

    /// <summary>Thêm luật: có dữ liệu biến thể, tối đa <see cref="Product.MaxVariantImages"/> ảnh (chi tiết do aggregate kiểm).</summary>
    /// <typeparam name="T">Kiểu lệnh.</typeparam>
    /// <param name="rule">Luật trên trường dữ liệu biến thể.</param>
    /// <returns>Luật để nối tiếp.</returns>
    public static IRuleBuilderOptions<T, VariantDataDto> VariantData<T>(this IRuleBuilder<T, VariantDataDto> rule) =>
        rule.NotNull().Must(x => (x.Images?.Length ?? 0) <= Product.MaxVariantImages).WithMessage($"Tối đa {Product.MaxVariantImages} ảnh.");
}
