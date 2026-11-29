using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>Máy trạng thái xuất bản của <see cref="Product"/> (BRD BR-CAT-05).</summary>
public sealed class ProductStatusTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static Product New()
    {
        var type = ProductType.Create("pot", 0, [new("vi", "Chậu")], [], Now).Value;
        return Product.Create(type, Guid.CreateVersion7(), [new("vi", "Chậu", null, "chau", null, null)], [], Now).Value;
    }

    [Fact(DisplayName = "ac239_1: luồng hợp lệ draft → in_review → rejected → in_review → published → paused → published → archived ghi lịch sử (từ, đến, ai, lúc nào, lý do)")]
    public void ac239_1_valid_flow_records_history()
    {
        var p = New();
        Assert.True(p.Transition(ProductActions.Submit, "editor", null, Now).IsSuccess);
        Assert.True(p.Transition(ProductActions.Reject, "reviewer", "Thiếu ảnh", Now.AddHours(1)).IsSuccess);
        Assert.True(p.Transition(ProductActions.Submit, "editor", null, Now.AddHours(2)).IsSuccess);
        Assert.True(p.Transition(ProductActions.Approve, "reviewer", null, Now.AddHours(3)).IsSuccess);
        Assert.True(p.Transition(ProductActions.Pause, "reviewer", "Hết vật liệu", Now.AddHours(4)).IsSuccess);
        Assert.True(p.Transition(ProductActions.Resume, "reviewer", null, Now.AddHours(5)).IsSuccess);
        Assert.True(p.Transition(ProductActions.Archive, "reviewer", null, Now.AddHours(6)).IsSuccess);
        Assert.Equal(ProductStatuses.Archived, p.Status);
        Assert.Equal(
        [
            ("draft", "in_review", "editor", (string?)null), ("in_review", "rejected", "reviewer", "Thiếu ảnh"), ("rejected", "in_review", "editor", null),
            ("in_review", "published", "reviewer", null), ("published", "paused", "reviewer", "Hết vật liệu"), ("paused", "published", "reviewer", null),
            ("published", "archived", "reviewer", null),
        ], p.StatusHistory.Select(h => (h.FromStatus, h.ToStatus, h.Actor, h.Reason)));
        Assert.Equal(Now.AddHours(3), p.StatusHistory[3].ChangedAt);
        Assert.IsType<ProductStatusChanged>(p.DomainEvents.Last());
    }

    [Fact(DisplayName = "ac239_1: chuyển sai luồng bị từ chối, không đổi trạng thái, không ghi lịch sử")]
    public void ac239_1_invalid_transition_rejected()
    {
        var p = New();
        foreach (var action in new[] { ProductActions.Approve, ProductActions.Reject, ProductActions.Pause, ProductActions.Resume, "publish" })
            Assert.Equal(ProductErrors.TransitionInvalid, p.Transition(action, "reviewer", "x", Now).Error);
        Assert.True(p.Transition(ProductActions.Archive, "editor", null, Now).IsSuccess);
        Assert.Equal(ProductErrors.TransitionInvalid, p.Transition(ProductActions.Submit, "editor", null, Now).Error);
        Assert.Equal(ProductStatuses.Archived, p.Status);
        Assert.Single(p.StatusHistory);
    }

    [Fact(DisplayName = "Từ chối và tạm dừng bắt buộc lý do; người gửi không tự duyệt/từ chối (tách nhiệm vụ)")]
    public void reason_required_and_separation_of_duties()
    {
        var p = New();
        Assert.True(p.Transition(ProductActions.Submit, "editor", null, Now).IsSuccess);
        Assert.Equal(ProductErrors.ReasonRequired, p.Transition(ProductActions.Reject, "reviewer", " ", Now).Error);
        Assert.Equal(SeparationOfDuties.SameActor, p.Transition(ProductActions.Approve, "editor", null, Now).Error);
        Assert.Equal(SeparationOfDuties.SameActor, p.Transition(ProductActions.Reject, "editor", "x", Now).Error);
        Assert.Equal(ProductStatuses.InReview, p.Status);
        Assert.True(p.Transition(ProductActions.Approve, "reviewer", null, Now).IsSuccess);
        Assert.Equal(ProductErrors.ReasonRequired, p.Transition(ProductActions.Pause, "reviewer", null, Now).Error);
    }
}
