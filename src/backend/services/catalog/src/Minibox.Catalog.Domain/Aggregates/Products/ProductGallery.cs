using System.Text.RegularExpressions;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Domain.Aggregates.Products;

/// <summary>Ảnh công khai đầu vào: tham chiếu <c>MediaImage</c> của service content.</summary>
/// <param name="MediaId">Id media ở service content (không FK xuyên service).</param>
/// <param name="VariantId">Biến thể; <c>null</c> = ảnh chung của sản phẩm.</param>
/// <param name="Alt">Alt theo locale, có <c>vi</c>.</param>
public sealed record MediaInput(Guid MediaId, Guid? VariantId, IReadOnlyCollection<LocalizedText> Alt);

/// <summary>Asset xem trước đầu vào: chỉ nhận mã băm, key suy ra từ đó.</summary>
/// <param name="Sha256">SHA-256 (hex thường) của asset đã tối ưu.</param>
/// <param name="VariantId">Biến thể; <c>null</c> = cả sản phẩm.</param>
public sealed record PreviewInput(string Sha256, Guid? VariantId);

/// <summary>Alt của ảnh ở một locale.</summary>
public sealed class ProductMediaAlt
{
    internal ProductMediaAlt(string locale, string text) => (Locale, Text) = (locale, text);

    /// <summary>Mã BCP 47.</summary>
    public string Locale { get; private set; }

    /// <summary>Nội dung alt.</summary>
    public string Text { get; private set; }
}

/// <summary>Tham chiếu một ảnh công khai của sản phẩm/biến thể.</summary>
public sealed class ProductMedia
{
    readonly List<ProductMediaAlt> _alt = [];

    ProductMedia(Guid id) => Id = id;

    internal ProductMedia(Guid id, int position, MediaInput input, IEnumerable<LocalizedText> alt) : this(id)
    {
        (Position, MediaId, VariantId) = (position, input.MediaId, input.VariantId);
        _alt.AddRange(alt.Select(a => new ProductMediaAlt(a.Locale, a.Text)));
    }

    /// <summary>Id (UUIDv7).</summary>
    public Guid Id { get; private set; }

    /// <summary>Thứ tự hiển thị từ 0.</summary>
    public int Position { get; private set; }

    /// <summary>Id media ở service content.</summary>
    public Guid MediaId { get; private set; }

    /// <summary>Biến thể; <c>null</c> = ảnh chung.</summary>
    public Guid? VariantId { get; private set; }

    /// <summary>Alt theo locale.</summary>
    public IReadOnlyList<ProductMediaAlt> Alt => _alt;
}

/// <summary>Asset xem trước 3D ở bucket <see cref="Bucket"/>. Key luôn là <c>preview/{sha256}.glb</c> — object riêng đã tối ưu, không thể là
/// <c>files/{uploadId}</c> của file in.</summary>
public sealed class ProductPreview
{
    /// <summary>Bucket chứa asset xem trước (spec §7.1), tách khỏi <c>catalog-files</c>.</summary>
    public const string Bucket = "catalog-preview";

    ProductPreview(Guid id) => Id = id;

    internal ProductPreview(Guid id, int position, PreviewInput input) : this(id) =>
        (Position, Sha256, VariantId) = (position, input.Sha256, input.VariantId);

    /// <summary>Id (UUIDv7).</summary>
    public Guid Id { get; private set; }

    /// <summary>Thứ tự từ 0.</summary>
    public int Position { get; private set; }

    /// <summary>SHA-256 (hex thường) của asset xem trước.</summary>
    public string Sha256 { get; private set; } = "";

    /// <summary>Biến thể; <c>null</c> = cả sản phẩm.</summary>
    public Guid? VariantId { get; private set; }

    /// <summary>Key trong <see cref="Bucket"/>.</summary>
    public string Key => KeyOf(Sha256);

    /// <summary>Key của asset xem trước theo mã băm.</summary>
    /// <param name="sha256">SHA-256 hex thường.</param>
    /// <returns><c>preview/{sha256}.glb</c>.</returns>
    public static string KeyOf(string sha256) => $"preview/{sha256}.glb";
}

/// <summary>Đã thay danh sách ảnh công khai của sản phẩm.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="MediaIds">Id media theo thứ tự mới.</param>
public sealed record ProductMediaChanged(Guid ProductId, Guid[] MediaIds) : IDomainEvent;

/// <summary>Đã thay danh sách asset xem trước của sản phẩm.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Keys">Key asset trong <see cref="ProductPreview.Bucket"/>.</param>
public sealed record ProductPreviewsChanged(Guid ProductId, string[] Keys) : IDomainEvent;

/// <summary>Media của sản phẩm (BRD §4.2, spec §7.1): ảnh công khai (tham chiếu content) có thứ tự, alt theo locale, và asset xem trước 3D tách
/// khỏi file in. Id = id sản phẩm; bảng <c>product_gallery</c>.</summary>
public sealed partial class ProductGallery : AggregateRoot<Guid>
{
    /// <summary>Số mục tối đa mỗi loại.</summary>
    public const int MaxItems = 50;

    /// <summary>Độ dài tối đa của alt.</summary>
    public const int AltMaxLength = 300;

    readonly List<ProductMedia> _items = [];
    readonly List<ProductPreview> _previews = [];

    ProductGallery(Guid id) : base(id) { }

    /// <summary>Phiên bản (cột <c>version</c>).</summary>
    public long Version { get; private set; }

    /// <summary>Ảnh công khai theo thứ tự.</summary>
    public IReadOnlyList<ProductMedia> Items => _items;

    /// <summary>Asset xem trước theo thứ tự.</summary>
    public IReadOnlyList<ProductPreview> Previews => _previews;

    /// <summary>Tạo bộ media trống cho sản phẩm.</summary>
    /// <param name="productId">Sản phẩm (đã kiểm tồn tại).</param>
    /// <returns>Bộ media mới.</returns>
    public static ProductGallery Create(Guid productId) => new(productId);

    /// <summary>Thay toàn bộ ảnh công khai; thứ tự = thứ tự mảng.</summary>
    /// <param name="items">Ảnh mới (tối đa <see cref="MaxItems"/>).</param>
    /// <param name="variantIds">Id biến thể của sản phẩm, để kiểm biến thể của ảnh.</param>
    /// <param name="now">Thời điểm (sinh UUIDv7).</param>
    /// <returns>Thành công; lỗi <see cref="ProductMediaErrors.MediaInvalid"/> hoặc <see cref="ProductMediaErrors.VariantNotInProduct"/>.</returns>
    public Result SetMedia(IReadOnlyCollection<MediaInput> items, IReadOnlyCollection<Guid> variantIds, DateTimeOffset now)
    {
        if (items is null || items.Count > MaxItems)
            return ProductMediaErrors.MediaInvalid;
        var built = new List<ProductMedia>();
        foreach (var item in items)
        {
            if (item is null || item.MediaId == Guid.Empty || LocalizedText.Clean(item.Alt, AltMaxLength) is not { Length: > 0 } alt)
                return ProductMediaErrors.MediaInvalid;
            if (item.VariantId is { } v && !variantIds.Contains(v))
                return ProductMediaErrors.VariantNotInProduct;
            built.Add(new ProductMedia(Guid.CreateVersion7(now), built.Count, item, alt));
        }
        _items.Clear();
        _items.AddRange(built);
        Raise(new ProductMediaChanged(Id, built.Select(m => m.MediaId).ToArray()));
        return Result.Success();
    }

    /// <summary>Thay toàn bộ asset xem trước 3D. Chỉ nhận mã băm: key luôn là <c>preview/{sha256}.glb</c> ở <see cref="ProductPreview.Bucket"/>,
    /// nên không thể trỏ tới file in (<c>files/{uploadId}</c> ở <c>catalog-files</c>).</summary>
    /// <param name="previews">Asset mới (tối đa <see cref="MaxItems"/>).</param>
    /// <param name="variantIds">Id biến thể của sản phẩm.</param>
    /// <param name="now">Thời điểm (sinh UUIDv7).</param>
    /// <returns>Thành công; lỗi <see cref="ProductMediaErrors.PreviewInvalid"/> hoặc <see cref="ProductMediaErrors.VariantNotInProduct"/>.</returns>
    public Result SetPreviews(IReadOnlyCollection<PreviewInput> previews, IReadOnlyCollection<Guid> variantIds, DateTimeOffset now)
    {
        if (previews is null || previews.Count > MaxItems || previews.Any(p => p?.Sha256 is null || !Sha256Hex().IsMatch(p.Sha256)))
            return ProductMediaErrors.PreviewInvalid;
        if (previews.Any(p => p.VariantId is { } v && !variantIds.Contains(v)))
            return ProductMediaErrors.VariantNotInProduct;
        var built = previews.Select((p, i) => new ProductPreview(Guid.CreateVersion7(now), i, p)).ToList();
        _previews.Clear();
        _previews.AddRange(built);
        Raise(new ProductPreviewsChanged(Id, built.Select(p => p.Key).ToArray()));
        return Result.Success();
    }

    [GeneratedRegex(@"^[0-9a-f]{64}\z")]
    private static partial Regex Sha256Hex();
}
