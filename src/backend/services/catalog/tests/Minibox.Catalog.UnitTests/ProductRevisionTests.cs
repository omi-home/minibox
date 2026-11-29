using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>Bản sửa chờ duyệt của sản phẩm đang bán (BR-CAT-05).</summary>
public sealed class ProductRevisionTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static (Product Product, ProductVariant Variant) Published()
    {
        var type = ProductType.Create("pot", 0, [new("vi", "Chậu")], [], Now).Value;
        var p = Product.Create(type, Guid.CreateVersion7(), [new("vi", "Chậu", null, "chau", null, null)], [], Now).Value;
        var v = p.AddVariant(type, "POT-1", [], new(TrackingModes.Sku, SupplyMethods.StockOnly, 250, null, null, null, []), Now).Value;
        p.SetVariantPrice(v.Id, 100_000, "staff", Now);
        p.Transition(ProductActions.Submit, "a", null, Now);
        p.Transition(ProductActions.Approve, "b", null, Now);
        return (p, v);
    }

    [Fact(DisplayName = "ac239_4: ghi giá vào bản sửa không đổi giá đang bán; duyệt (người khác) mới áp giá và ghi lịch sử")]
    public void ac239_4_price_applied_only_on_approval()
    {
        var (p, v) = Published();
        var r = ProductRevision.Create(p.Id, "editor", Now);
        Assert.True(r.StagePrice(p, v.Id, 150_000).IsSuccess);
        Assert.Equal(100_000L, v.Price);
        Assert.True(r.Submit("editor").IsSuccess);
        Assert.Equal(SeparationOfDuties.SameActor, r.Approve(p, "editor", Now).Error);
        Assert.Equal(100_000L, v.Price);
        Assert.True(r.Approve(p, "reviewer", Now).IsSuccess);
        Assert.Equal((150_000L, RevisionStatuses.Applied, 2), (v.Price, r.Status, v.PriceHistory.Count));
    }

    [Fact(DisplayName = "ac239_4: bản sửa chờ duyệt bị khoá; từ chối cần lý do và cho sửa lại; giá/biến thể sai bị từ chối")]
    public void ac239_4_locked_and_rejected()
    {
        var (p, v) = Published();
        var r = ProductRevision.Create(p.Id, "editor", Now);
        Assert.Equal(ProductErrors.RevisionTransitionInvalid, r.Submit("editor").Error); // trống
        Assert.Equal(ProductErrors.PriceInvalid, r.StagePrice(p, v.Id, 0).Error);
        Assert.Equal(ProductErrors.VariantNotFound, r.StagePrice(p, Guid.NewGuid(), 5).Error);
        Assert.True(r.StagePrice(p, v.Id, 120_000).IsSuccess);
        Assert.True(r.Submit("editor").IsSuccess);
        Assert.Equal(ProductErrors.RevisionLocked, r.StagePrice(p, v.Id, 130_000).Error);
        Assert.Equal(ProductErrors.ReasonRequired, r.Reject("reviewer", " ").Error);
        Assert.True(r.Reject("reviewer", "Thấp quá").IsSuccess);
        Assert.True(r.StagePrice(p, v.Id, 130_000).IsSuccess);
        Assert.Equal(RevisionStatuses.Draft, r.Status);
        Assert.Equal([new PriceChange(v.Id, 130_000)], r.Prices);
    }

    [Fact(DisplayName = "ac239_4: thông tin an toàn trong bản sửa được kiểm như khi đặt thẳng và chỉ áp khi duyệt")]
    public void ac239_4_safety_applied_on_approval()
    {
        var (p, _) = Published();
        var r = ProductRevision.Create(p.Id, "editor", Now);
        Assert.Equal(ProductErrors.UsageInvalid, r.StageSafety([new("en", "x")], []).Error); // thiếu vi
        Assert.True(r.StageSafety([new("vi", "Dùng 5V")], []).IsSuccess);
        Assert.Empty(p.Usage);
        r.Submit("editor");
        Assert.True(r.Approve(p, "reviewer", Now).IsSuccess);
        Assert.Equal("Dùng 5V", Assert.Single(p.Usage).Text);
    }
}
