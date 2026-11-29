using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>Bất biến biến thể của <see cref="Product"/>: tổ hợp được chọn, SKU, chế độ theo dõi, dữ liệu riêng, vô hiệu/kích hoạt.</summary>
public sealed class ProductVariantTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static LocalizedLabel[] Vi(string label) => [new("vi", label)];

    static ProductType Lamp() => ProductType.Create("lamp", 0, Vi("Đèn"),
    [
        new("color", AttributeTypes.Select, null, true, true, Vi("Màu"), [new("white", Vi("Trắng")), new("black", Vi("Đen"))]),
        new("size", AttributeTypes.Select, null, true, true, Vi("Cỡ"), [new("s", Vi("Nhỏ")), new("m", Vi("Vừa"))]),
        new("wattage", AttributeTypes.Number, "W", false, false, Vi("Công suất"), []),
    ], Now).Value;

    static Product New(ProductType type) => Product.Create(type, Guid.CreateVersion7(), [new("vi", "Đèn", null, "den", null, null)], [], Now).Value;

    static VariantOptionInput[] O(string color, string size) => [new("color", color), new("size", size)];

    static VariantData D(string tracking = TrackingModes.Sku, int? weight = 250, params string[] images) => new(tracking, SupplyMethods.StockOnly, weight, 100, 100, 200, images);

    [Fact(DisplayName = "ac237_1: SKU trùng (không phân biệt hoa thường) trong sản phẩm bị từ chối; SKU sai dạng bị từ chối; SKU chuẩn hoá chữ hoa")]
    public void ac237_1_sku_unique_and_valid()
    {
        var type = Lamp();
        var p = New(type);
        var v = p.AddVariant(type, " lamp-w-s ", O("white", "s"), D(), Now).Value;
        Assert.Equal("LAMP-W-S", v.Sku);
        Assert.Equal(ProductErrors.SkuTaken, p.AddVariant(type, "LAMP-w-S", O("black", "s"), D(), Now).Error);
        foreach (var bad in new[] { "", "-LAMP", "LAMP W", "ĐÈN", new string('A', 65) })
            Assert.Equal(ProductErrors.SkuInvalid, p.AddVariant(type, bad, O("black", "s"), D(), Now).Error);
        Assert.Single(p.Variants);
    }

    [Fact(DisplayName = "ac237_2: chỉ tổ hợp được chọn mới thành biến thể (không sinh mọi tổ hợp); tổ hợp lặp, thiếu thuộc tính, giá trị ngoài danh sách hoặc thuộc tính mô tả bị từ chối")]
    public void ac237_2_only_chosen_combinations()
    {
        var type = Lamp();
        var p = New(type);
        Assert.True(p.AddVariant(type, "L-W-S", O("white", "s"), D(), Now).IsSuccess);
        Assert.True(p.AddVariant(type, "L-B-M", O("black", "m"), D(), Now).IsSuccess);
        Assert.Equal(2, p.Variants.Count); // 2 trong 4 tổ hợp có thể
        var byId = type.Attributes.ToDictionary(a => a.Id, a => a.Code);
        Assert.Equal(["color=white", "size=s"], p.Variants[0].Options.Select(o => $"{byId[o.AttributeId]}={o.Value}").Order());

        Assert.Equal(ProductErrors.VariantCombinationTaken, p.AddVariant(type, "L-W-S2", [new("size", "s"), new("color", "white")], D(), Now).Error);
        Assert.Equal(ProductErrors.VariantOptionsInvalid, p.AddVariant(type, "L-X", [new("color", "white")], D(), Now).Error);
        Assert.Equal(ProductErrors.VariantOptionsInvalid, p.AddVariant(type, "L-X", O("red", "s"), D(), Now).Error);
        Assert.Equal(ProductErrors.VariantOptionsInvalid, p.AddVariant(type, "L-X", [.. O("white", "m"), new("wattage", "5")], D(), Now).Error);
        Assert.Equal(ProductErrors.VariantOptionsInvalid, p.AddVariant(type, "L-X", [.. O("white", "m"), new("color", "black")], D(), Now).Error);
        Assert.Equal(2, p.Variants.Count);
    }

    [Fact(DisplayName = "Nhóm không có thuộc tính tạo biến thể: sản phẩm có đúng một biến thể (tổ hợp rỗng) để mang SKU")]
    public void simple_product_has_single_variant()
    {
        var type = ProductType.Create("pot", 0, Vi("Chậu"), [], Now).Value;
        var p = New(type);
        Assert.True(p.AddVariant(type, "POT-1", [], D(), Now).IsSuccess);
        Assert.Equal(ProductErrors.VariantCombinationTaken, p.AddVariant(type, "POT-2", [], D(), Now).Error);
    }

    [Fact(DisplayName = "ac237_3: biến thể bị vô hiệu không còn đặt được (Active=false, sự kiện mang trạng thái); kích hoạt lại được; idempotent")]
    public void ac237_3_deactivate_variant()
    {
        var type = Lamp();
        var p = New(type);
        var v = p.AddVariant(type, "L-W-S", O("white", "s"), D(), Now).Value;
        Assert.True(v.Active);
        var before = p.DomainEvents.Count;
        Assert.True(p.SetVariantActive(v.Id, false).IsSuccess);
        Assert.False(v.Active);
        var changed = Assert.IsType<ProductVariantChanged>(p.DomainEvents.Last());
        Assert.Equal((v.Id, "L-W-S", false), (changed.VariantId, changed.Sku, changed.Active));
        Assert.True(p.SetVariantActive(v.Id, false).IsSuccess);
        Assert.Equal(before + 1, p.DomainEvents.Count);
        Assert.True(p.SetVariantActive(v.Id, true).IsSuccess);
        Assert.True(v.Active);
        Assert.Equal(ProductErrors.VariantNotFound, p.SetVariantActive(Guid.CreateVersion7(), false).Error);
    }

    [Fact(DisplayName = "ac237_4: mỗi biến thể lưu chế độ theo dõi sku/lot/serial; chế độ khác bị từ chối; sửa được")]
    public void ac237_4_tracking_mode()
    {
        var type = Lamp();
        var p = New(type);
        var v = p.AddVariant(type, "L-W-S", O("white", "s"), D(TrackingModes.Serial), Now).Value;
        Assert.Equal(TrackingModes.Serial, v.TrackingMode);
        Assert.Equal(ProductErrors.VariantDataInvalid, p.AddVariant(type, "L-B-S", O("black", "s"), D("batch"), Now).Error);
        Assert.True(p.UpdateVariant(v.Id, D(TrackingModes.Lot)).IsSuccess);
        Assert.Equal(TrackingModes.Lot, v.TrackingMode);
    }

    [Fact(DisplayName = "Dữ liệu riêng của biến thể: khối lượng/kích thước dương, ảnh không rỗng và tối đa 20; sửa thay trọn")]
    public void variant_data()
    {
        var type = Lamp();
        var p = New(type);
        var v = p.AddVariant(type, "L-W-S", O("white", "s"), D(images: ["lamp/w-s-1.webp"]), Now).Value;
        Assert.Equal((250, 100, 100, 200), (v.WeightGrams, v.LengthMm, v.WidthMm, v.HeightMm));
        Assert.Equal(["lamp/w-s-1.webp"], v.Images);
        Assert.Equal(ProductErrors.VariantDataInvalid, p.UpdateVariant(v.Id, D(weight: 0)).Error);
        Assert.Equal(ProductErrors.VariantDataInvalid, p.UpdateVariant(v.Id, D(images: [" "])).Error);
        Assert.Equal(ProductErrors.VariantDataInvalid, p.UpdateVariant(v.Id, D(images: [.. Enumerable.Range(0, 21).Select(i => $"a/{i}.webp")])).Error);
        Assert.Equal(250, v.WeightGrams);
        Assert.True(p.UpdateVariant(v.Id, new VariantData(TrackingModes.Sku, SupplyMethods.StockOnly, null, null, null, null, [])).IsSuccess);
        Assert.Equal((null, (int?)null), (v.WeightGrams, v.HeightMm));
        Assert.Empty(v.Images);
        Assert.Equal(ProductErrors.VariantNotFound, p.UpdateVariant(Guid.CreateVersion7(), D()).Error);
    }

    [Fact(DisplayName = "Sản phẩm đã có biến thể không đổi nhóm được (biến thể tham chiếu thuộc tính của nhóm)")]
    public void product_type_locked_by_variants()
    {
        var type = Lamp();
        var p = New(type);
        p.AddVariant(type, "L-W-S", O("white", "s"), D(), Now);
        var pot = ProductType.Create("pot", 0, Vi("Chậu"), [], Now).Value;
        Assert.Equal(ProductErrors.ProductTypeLocked, p.Update(pot, p.CategoryId, [new("vi", "Đèn", null, "den", null, null)], [], Now).Error);
        Assert.True(p.Update(type, p.CategoryId, [new("vi", "Đèn", null, "den", null, null)], [], Now).IsSuccess);
    }

    [Fact(DisplayName = "Nhóm sản phẩm: thuộc tính tạo biến thể đang dùng không bỏ, không tắt cờ tạo biến thể, không bỏ giá trị đang dùng")]
    public void product_type_blocks_variant_attribute_in_use()
    {
        var type = Lamp();
        var color = type.Attributes.Single(a => a.Code == "color");
        var inUse = new[] { new AttributeUsage(color.Id, "white") };
        AttributeSpec Spec(ProductAttribute a) => new(a.Code, a.DataType, a.Unit, a.Required, a.Variant,
            a.Translations.Select(t => new LocalizedLabel(t.Locale, t.Label)).ToArray(),
            a.Values.Select(v => new AttributeValueSpec(v.Code, v.Translations.Select(t => new LocalizedLabel(t.Locale, t.Label)).ToArray())).ToArray());
        AttributeSpec[] With(Func<AttributeSpec, AttributeSpec> change) => type.Attributes.Select(Spec).Select(s => s.Code == "color" ? change(s) : s).ToArray();

        Assert.Equal(ProductTypeErrors.AttributeInUse, type.Update(0, Vi("Đèn"), With(s => s with { Variant = false }), Now, inUse).Error);
        Assert.Equal(ProductTypeErrors.AttributeInUse, type.Update(0, Vi("Đèn"), With(s => s with { Values = [s.Values[1]] }), Now, inUse).Error);
        Assert.True(type.Update(0, Vi("Đèn"), With(s => s with { Values = [s.Values[0]] }), Now, inUse).IsSuccess);
    }
}
