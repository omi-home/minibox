using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>Giá bán theo biến thể (bigint VND) và lịch sử thay đổi giá.</summary>
public sealed class VariantPriceTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static (Product Product, ProductVariant Variant) NewVariant()
    {
        var type = ProductType.Create("pot", 0, [new("vi", "Chậu")], [], Now).Value;
        var p = Product.Create(type, Guid.CreateVersion7(), [new("vi", "Chậu", null, "chau", null, null)], [], Now).Value;
        var v = p.AddVariant(type, "POT-1", [], new(TrackingModes.Sku, SupplyMethods.StockOnly, 250, null, null, null, []), Now).Value;
        return (p, v);
    }

    [Fact(DisplayName = "ac241_1: giá bán là số nguyên VND theo biến thể; mỗi lần đổi ghi lịch sử (giá, ai, lúc nào); đặt lại cùng giá không ghi thêm")]
    public void ac241_1_price_with_history()
    {
        var (p, v) = NewVariant();
        Assert.Null(v.Price);
        Assert.True(p.SetVariantPrice(v.Id, 150_000, "staff-1", Now).IsSuccess);
        Assert.True(p.SetVariantPrice(v.Id, 175_000, "staff-2", Now.AddDays(1)).IsSuccess);
        Assert.True(p.SetVariantPrice(v.Id, 175_000, "staff-3", Now.AddDays(2)).IsSuccess);
        Assert.Equal(175_000L, v.Price);
        Assert.Equal([(150_000L, "staff-1", Now), (175_000L, "staff-2", Now.AddDays(1))],
            v.PriceHistory.Select(h => (h.Price, h.ChangedBy, h.ChangedAt)));
        var changed = Assert.IsType<ProductVariantPriceChanged>(p.DomainEvents.Last());
        Assert.Equal((v.Id, (long?)150_000, 175_000L), (changed.VariantId, changed.OldPrice, changed.Price));
    }

    [Fact(DisplayName = "Giá ngoài 1..MaxPrice hoặc biến thể không có bị từ chối, không đổi gì")]
    public void invalid_price_rejected()
    {
        var (p, v) = NewVariant();
        foreach (var bad in new[] { 0L, -1L, Product.MaxPrice + 1 })
            Assert.Equal(ProductErrors.PriceInvalid, p.SetVariantPrice(v.Id, bad, "staff-1", Now).Error);
        Assert.Equal(ProductErrors.VariantNotFound, p.SetVariantPrice(Guid.NewGuid(), 1000, "staff-1", Now).Error);
        Assert.Null(v.Price);
        Assert.Empty(v.PriceHistory);
    }

    [Fact(DisplayName = "ac241_2: cập nhật cấu phần chi phí ước tính không đổi giá bán và không ghi lịch sử giá; tổng ước tính = tổng cấu phần")]
    public void ac241_2_cost_does_not_change_price()
    {
        var (p, v) = NewVariant();
        Assert.True(p.SetVariantPrice(v.Id, 200_000, "staff-1", Now).IsSuccess);
        var cost = new CostEstimate(30_000, 20_000, 15_000, 5_000, 4_000, 3_000, 2_000);
        Assert.True(p.SetVariantCost(v.Id, cost).IsSuccess);
        Assert.True(p.SetVariantCost(v.Id, cost with { Material = 90_000 }).IsSuccess);
        Assert.Equal(200_000L, v.Price);
        Assert.Single(v.PriceHistory);
        Assert.Equal(139_000L, v.Cost!.Total);
        Assert.IsType<ProductVariantCostChanged>(p.DomainEvents.Last());
    }

    [Fact(DisplayName = "Cấu phần chi phí âm hoặc vượt MaxPrice bị từ chối, không đổi gì")]
    public void invalid_cost_rejected()
    {
        var (p, v) = NewVariant();
        Assert.Equal(ProductErrors.CostInvalid, p.SetVariantCost(v.Id, new CostEstimate(-1, 0, 0, 0, 0, 0, 0)).Error);
        Assert.Equal(ProductErrors.CostInvalid, p.SetVariantCost(v.Id, new CostEstimate(0, 0, 0, 0, 0, 0, Product.MaxPrice + 1)).Error);
        Assert.Equal(ProductErrors.VariantNotFound, p.SetVariantCost(Guid.NewGuid(), new CostEstimate(0, 0, 0, 0, 0, 0, 0)).Error);
        Assert.Null(v.Cost);
    }
}
