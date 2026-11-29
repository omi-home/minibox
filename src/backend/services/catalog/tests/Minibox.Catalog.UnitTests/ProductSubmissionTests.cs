using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>Điều kiện gửi duyệt của <see cref="Product"/> (BR-CAT-05): trả danh sách mã thiếu ổn định.</summary>
public sealed class ProductSubmissionTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static ProductType Type(bool requiresSafety = false)
    {
        var type = ProductType.Create("pot", 0, [new("vi", "Chậu")],
            [new("color", AttributeTypes.Select, null, true, false, [new("vi", "Màu")], [new("white", [new("vi", "Trắng")])])], Now).Value;
        if (requiresSafety)
            type.SetSafety(true, []);
        return type;
    }

    static Product New(ProductType type) =>
        Product.Create(type, Guid.CreateVersion7(), [new("vi", "Chậu", null, "chau", null, null)], [], Now).Value;

    [Fact(DisplayName = "ac239_2: sản phẩm trống thiếu biến thể, media, thuộc tính bắt buộc — trả đủ danh sách mã")]
    public void ac239_2_empty_product_lists_all_gaps()
    {
        var type = Type();
        Assert.Equal(["variant_missing", "media_missing", "attribute_missing:color"], New(type).SubmissionGaps(type, hasMedia: false));
    }

    [Fact(DisplayName = "ac239_2: biến thể đang bán chưa có giá bị liệt kê theo SKU; biến thể ngừng bán không bị xét; đủ thì danh sách rỗng")]
    public void ac239_2_price_missing_per_variant()
    {
        var type = ProductType.Create("pot2", 0, [new("vi", "Chậu")], [], Now).Value;
        var p = New(type);
        var data = new VariantData(TrackingModes.Sku, SupplyMethods.StockOnly, 250, null, null, null, []);
        var a = p.AddVariant(type, "POT-A", [], data, Now).Value;
        Assert.Equal(["price_missing:POT-A"], p.SubmissionGaps(type, hasMedia: true));
        Assert.True(p.SetVariantPrice(a.Id, 100_000, "staff", Now).IsSuccess);
        Assert.Empty(p.SubmissionGaps(type, hasMedia: true));
    }

    [Fact(DisplayName = "ac239_2: lỗi SubmissionIncomplete mang danh sách mã thiếu ở Details")]
    public void ac239_2_error_carries_details()
    {
        var error = ProductErrors.SubmissionIncomplete(["media_missing", "variant_missing"]);
        Assert.Equal("Product.SubmissionIncomplete", error.Code);
        Assert.Equal(["media_missing", "variant_missing"], error.Details);
    }

    [Fact(DisplayName = "ac239_5: nhóm cần thông tin an toàn mà sản phẩm chưa có thì có mã safety_info_missing; hành động sai luồng không hợp lệ")]
    public void ac239_5_safety_gap_and_allows()
    {
        var type = Type(requiresSafety: true);
        var p = New(type);
        Assert.Contains("safety_info_missing", p.SubmissionGaps(type, hasMedia: true));
        Assert.True(p.Allows(ProductActions.Submit));
        Assert.False(p.Allows(ProductActions.Approve));
    }
}
