using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;
using Minibox.Catalog.Domain.Services;

namespace Minibox.Catalog.UnitTests;

/// <summary>Phương thức cung cấp của biến thể và <see cref="Supply"/>: tách phần có sẵn/cần in, nhãn hiển thị.</summary>
public sealed class SupplyTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static VariantData D(string? supply) => new(TrackingModes.Sku, supply!, null, null, null, null, []);

    [Fact(DisplayName = "ac238_1: biến thể bắt buộc có một phương thức cung cấp hợp lệ (tạo và sửa); lưu đúng phương thức")]
    public void ac238_1_variant_requires_supply_method()
    {
        var type = ProductType.Create("pot", 0, [new("vi", "Chậu")], [], Now).Value;
        var p = Product.Create(type, Guid.CreateVersion7(), [new("vi", "Chậu", null, "chau", null, null)], [], Now).Value;
        Assert.Equal(ProductErrors.VariantDataInvalid, p.AddVariant(type, "POT-1", [], D(null), Now).Error);
        Assert.Equal(ProductErrors.VariantDataInvalid, p.AddVariant(type, "POT-1", [], D("preorder"), Now).Error);
        var v = p.AddVariant(type, "POT-1", [], D(SupplyMethods.StockThenMake), Now).Value;
        Assert.Equal(SupplyMethods.StockThenMake, v.SupplyMethod);
        Assert.Equal(ProductErrors.VariantDataInvalid, p.UpdateVariant(v.Id, D("")).Error);
        Assert.True(p.UpdateVariant(v.Id, D(SupplyMethods.MadeToOrder)).IsSuccess);
        Assert.Equal(SupplyMethods.MadeToOrder, v.SupplyMethod);
        Assert.Equal(SupplyMethods.MadeToOrder, Assert.IsType<ProductVariantChanged>(p.DomainEvents.Last()).SupplyMethod);
    }

    [Theory(DisplayName = "ac238_2: tách số lượng theo tồn khả dụng — stock_then_make lấy tồn trước, thiếu thành phần cần in; stock_only phần thiếu không bán được; made_to_order in hết")]
    [InlineData(SupplyMethods.StockThenMake, 5, 3, 3, 2, 0)]
    [InlineData(SupplyMethods.StockThenMake, 2, 3, 2, 0, 0)]
    [InlineData(SupplyMethods.StockThenMake, 4, 0, 0, 4, 0)]
    [InlineData(SupplyMethods.StockOnly, 5, 3, 3, 0, 2)]
    [InlineData(SupplyMethods.StockOnly, 1, 3, 1, 0, 0)]
    [InlineData(SupplyMethods.MadeToOrder, 5, 3, 0, 5, 0)]
    public void ac238_2_split_by_available_stock(string method, int quantity, int available, int fromStock, int toMake, int unavailable) =>
        Assert.Equal(new SupplySplit(fromStock, toMake, unavailable), Supply.Split(method, quantity, available));

    [Fact(DisplayName = "Tách số lượng: tồn âm coi như 0; số lượng phải > 0, phương thức phải hợp lệ")]
    public void split_guards()
    {
        Assert.Equal(new SupplySplit(0, 2, 0), Supply.Split(SupplyMethods.StockThenMake, 2, -1));
        Assert.Throws<ArgumentOutOfRangeException>(() => Supply.Split(SupplyMethods.StockOnly, 0, 1));
        Assert.Throws<ArgumentException>(() => Supply.Split("preorder", 1, 1));
    }

    [Theory(DisplayName = "ac238_3: nhãn hiển thị đúng theo phương thức — có sẵn / cần in / hết hàng")]
    [InlineData(SupplyMethods.StockOnly, 2, new[] { SupplyLabels.InStock })]
    [InlineData(SupplyMethods.StockOnly, 0, new[] { SupplyLabels.OutOfStock })]
    [InlineData(SupplyMethods.MadeToOrder, 5, new[] { SupplyLabels.MadeToOrder })]
    [InlineData(SupplyMethods.StockThenMake, 2, new[] { SupplyLabels.InStock, SupplyLabels.MadeToOrder })]
    [InlineData(SupplyMethods.StockThenMake, 0, new[] { SupplyLabels.MadeToOrder })]
    public void ac238_3_labels_follow_method(string method, int available, string[] labels) =>
        Assert.Equal(labels, Supply.Labels(method, available));
}
