using Minibox.Catalog.Domain.Aggregates;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>Media sản phẩm: ảnh công khai có thứ tự và alt theo locale, asset xem trước tách khỏi file in (spec §7.1).</summary>
public sealed class ProductGalleryTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static LocalizedText[] Alt(string vi = "Đèn ngủ", string? en = null) => en is null ? [new("vi", vi)] : [new("vi", vi), new("en", en)];

    static ProductGallery New() => ProductGallery.Create(Guid.CreateVersion7());

    [Fact(DisplayName = "Ảnh công khai giữ thứ tự mảng, tham chiếu id media của content, alt theo locale")]
    public void media_keeps_order_and_alt()
    {
        var gallery = New();
        var (a, b, variant) = (Guid.CreateVersion7(), Guid.CreateVersion7(), Guid.CreateVersion7());

        var set = gallery.SetMedia([new(a, null, Alt(en: "Night lamp")), new(b, variant, Alt("Bản đen"))], [variant], Now);

        Assert.True(set.IsSuccess);
        Assert.Equal([a, b], gallery.Items.Select(m => m.MediaId));
        Assert.Equal([0, 1], gallery.Items.Select(m => m.Position));
        Assert.Equal(variant, gallery.Items[1].VariantId);
        Assert.Equal(["vi", "en"], gallery.Items[0].Alt.Select(x => x.Locale));
        Assert.Equal([a, b], ((ProductMediaChanged)gallery.DomainEvents[^1]).MediaIds);

        gallery.SetMedia([new(b, null, Alt())], [], Now);
        Assert.Equal([b], gallery.Items.Select(m => m.MediaId));
    }

    [Fact(DisplayName = "Ảnh thiếu id, alt sai locale/thiếu vi/quá dài, biến thể lạ hoặc quá nhiều ảnh bị từ chối, không đổi bộ cũ")]
    public void media_rejects_invalid()
    {
        var gallery = New();
        var keep = Guid.CreateVersion7();
        gallery.SetMedia([new(keep, null, Alt())], [], Now);

        Assert.Equal(ProductMediaErrors.MediaInvalid, gallery.SetMedia([new(Guid.Empty, null, Alt())], [], Now).Error);
        Assert.Equal(ProductMediaErrors.MediaInvalid, gallery.SetMedia([new(keep, null, [])], [], Now).Error);
        Assert.Equal(ProductMediaErrors.MediaInvalid, gallery.SetMedia([new(keep, null, [new("en", "Lamp")])], [], Now).Error);
        Assert.Equal(ProductMediaErrors.MediaInvalid, gallery.SetMedia([new(keep, null, [new("VI!", "x")])], [], Now).Error);
        Assert.Equal(ProductMediaErrors.MediaInvalid, gallery.SetMedia([new(keep, null, Alt(new string('x', ProductGallery.AltMaxLength + 1)))], [], Now).Error);
        Assert.Equal(ProductMediaErrors.MediaInvalid,
            gallery.SetMedia(Enumerable.Range(0, ProductGallery.MaxItems + 1).Select(_ => new MediaInput(keep, null, Alt())).ToArray(), [], Now).Error);
        Assert.Equal(ProductMediaErrors.VariantNotInProduct, gallery.SetMedia([new(keep, Guid.CreateVersion7(), Alt())], [], Now).Error);

        Assert.Equal([keep], gallery.Items.Select(m => m.MediaId));
    }

    [Fact(DisplayName = "ac243_3: asset xem trước luôn là preview/{sha256}.glb ở catalog-preview, không bao giờ trỏ tới file in (files/{id} ở catalog-files)")]
    public void ac243_3_preview_never_points_to_print_file()
    {
        var gallery = New();
        var hash = new string('a', 64);

        Assert.True(gallery.SetPreviews([new(hash, null)], [], Now).IsSuccess);
        var preview = Assert.Single(gallery.Previews);
        Assert.Equal(("catalog-preview", $"preview/{hash}.glb"), (ProductPreview.Bucket, preview.Key));
        Assert.DoesNotContain("catalog-files", ProductPreview.Bucket);
        Assert.StartsWith("preview/", preview.Key);
        Assert.Equal([$"preview/{hash}.glb"], ((ProductPreviewsChanged)gallery.DomainEvents[^1]).Keys);

        // Đầu vào là key/đường dẫn (kể cả key file in) bị từ chối: chỉ nhận SHA-256 hex thường.
        var printKey = $"files/{Guid.CreateVersion7()}";
        foreach (var bad in new[] { printKey, $"quarantine/{Guid.CreateVersion7()}", "../" + hash, hash.ToUpperInvariant(), hash[..63], hash + "\n", "", " "})
            Assert.Equal(ProductMediaErrors.PreviewInvalid, gallery.SetPreviews([new(bad, null)], [], Now).Error);
        Assert.Equal(ProductMediaErrors.PreviewInvalid, gallery.SetPreviews([new(null!, null)], [], Now).Error);
        Assert.Equal(ProductMediaErrors.VariantNotInProduct, gallery.SetPreviews([new(hash, Guid.CreateVersion7())], [], Now).Error);
        Assert.Equal([$"preview/{hash}.glb"], gallery.Previews.Select(p => p.Key));
    }
}
