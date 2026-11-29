using Minibox.Catalog.Domain.Aggregates;
using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>Thông tin sử dụng, cảnh báo theo nhóm và tuyên bố an toàn có căn cứ (BRD §4.3).</summary>
public sealed class ProductSafetyTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static (ProductType Type, Product Product) New()
    {
        var type = ProductType.Create("lamp", 0, [new("vi", "Đèn")], [], Now).Value;
        return (type, Product.Create(type, Guid.CreateVersion7(), [new("vi", "Đèn", null, "den", null, null)], [], Now).Value);
    }

    static SafetyClaimInput Claim(Guid evidence, string kind = SafetyClaimKinds.AquaticSafety) =>
        new(kind, evidence, [new LocalizedText("vi", "An toàn cho cá"), new LocalizedText("en", "Fish safe")]);

    [Fact(DisplayName = "ac240_1: nhóm đánh dấu bắt buộc thông tin an toàn thì sản phẩm thiếu thông tin bị coi là thiếu; có thông tin thì đạt")]
    public void ac240_1_required_safety_info()
    {
        var (type, product) = New();
        Assert.False(product.MissingSafetyInfo(type));
        Assert.True(type.SetSafety(true, [new LocalizedText("vi", "Không để trẻ em dưới 3 tuổi chơi"), new LocalizedText("en", "Not for children under 3")]).IsSuccess);
        Assert.True(product.MissingSafetyInfo(type));
        Assert.True(product.SetSafety([new LocalizedText("vi", "Dùng nguồn 5V, không quá 60°C")], [], Now).IsSuccess);
        Assert.False(product.MissingSafetyInfo(type));
        Assert.Equal(["en", "vi"], type.Warnings.Select(w => w.Locale).Order());
        Assert.IsType<ProductTypeSafetyChanged>(type.DomainEvents[^1]);
    }

    [Fact(DisplayName = "ac240_2: tuyên bố an toàn thủy sinh/vật liệu thiếu tệp căn cứ thì không lưu được; có căn cứ thì lưu, thay hết bộ cũ")]
    public void ac240_2_claim_requires_evidence()
    {
        var (_, product) = New();
        foreach (var kind in SafetyClaimKinds.All)
            Assert.Equal(ProductErrors.ClaimEvidenceMissing, product.SetSafety([], [Claim(Guid.Empty, kind)], Now).Error);
        Assert.Empty(product.SafetyClaims);

        var evidence = Guid.CreateVersion7();
        Assert.True(product.SetSafety([], [Claim(evidence), Claim(evidence, SafetyClaimKinds.Material)], Now).IsSuccess);
        Assert.Equal([SafetyClaimKinds.AquaticSafety, SafetyClaimKinds.Material], product.SafetyClaims.Select(c => c.Kind));
        Assert.True(product.SetSafety([], [Claim(evidence, SafetyClaimKinds.Material)], Now).IsSuccess);
        Assert.Equal(evidence, Assert.Single(product.SafetyClaims).EvidenceUploadId);
    }

    [Theory(DisplayName = "Nội dung an toàn sai bị từ chối: thiếu vi, locale lặp/sai, rỗng/quá dài; loại tuyên bố lạ")]
    [InlineData("en", "Text", "Product.UsageInvalid")]
    [InlineData("vi", "", "Product.UsageInvalid")]
    [InlineData("VI", "Text", "Product.UsageInvalid")]
    public void invalid_usage(string locale, string text, string code) =>
        Assert.Equal(code, New().Product.SetSafety([new LocalizedText(locale, text)], [], Now).Error.Code);

    [Fact(DisplayName = "Tuyên bố loại lạ hoặc thiếu nội dung vi bị từ chối; cảnh báo nhóm thiếu vi bị từ chối")]
    public void invalid_claim_and_warning()
    {
        var (type, product) = New();
        Assert.Equal(ProductErrors.ClaimInvalid, product.SetSafety([], [Claim(Guid.CreateVersion7(), "medical")], Now).Error);
        Assert.Equal(ProductErrors.ClaimInvalid,
            product.SetSafety([], [new SafetyClaimInput(SafetyClaimKinds.Material, Guid.CreateVersion7(), [new LocalizedText("en", "Heat 80C")])], Now).Error);
        Assert.Equal(ProductTypeErrors.WarningInvalid, type.SetSafety(true, [new LocalizedText("en", "Small parts")]).Error);
        Assert.False(type.RequiresSafetyInfo);
    }
}
