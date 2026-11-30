using Minibox.Catalog.Domain.Aggregates.Taxa;

namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Loại đối tượng có slug công khai và lịch sử slug.</summary>
public static class SlugKinds
{
    /// <summary>Sản phẩm (chỉ <c>published</c>).</summary>
    public const string Product = "product";

    /// <summary>Danh mục đang hoạt động.</summary>
    public const string Category = "category";

    /// <summary>Bộ sưu tập đang hoạt động.</summary>
    public const string Collection = TaxonKinds.Collection;

    /// <summary>Thẻ đang hoạt động.</summary>
    public const string Tag = TaxonKinds.Tag;

    /// <summary>Kiểm giá trị là một loại hợp lệ.</summary>
    /// <param name="kind">Giá trị cần kiểm.</param>
    /// <returns><c>true</c> nếu thuộc các hằng trên.</returns>
    public static bool IsValid(string? kind) => kind is Product or Category or Collection or Tag;
}

/// <summary>Slug hiện hành ở một locale.</summary>
/// <param name="Locale">Locale.</param>
/// <param name="Slug">Slug.</param>
public sealed record LocaleSlug(string Locale, string Slug);

/// <summary>Port tra slug cũ → slug hiện hành (redirect 301 ở shop).</summary>
public interface ISlugRedirectReadService
{
    /// <summary>Tìm đối tượng công khai từng dùng <paramref name="slug"/> ở một locale thuộc <paramref name="locales"/> và đọc slug hiện hành của nó.</summary>
    /// <param name="kind">Loại (<see cref="SlugKinds"/>).</param>
    /// <param name="slug">Slug cũ.</param>
    /// <param name="locales">Chuỗi fallback.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Slug hiện hành thuộc <paramref name="locales"/> của đối tượng đổi slug gần nhất; rỗng nếu <paramref name="slug"/> đang là slug hiện hành
    /// của một đối tượng công khai (ưu tiên slug hiện hành), không có trong lịch sử, hoặc đối tượng không công khai.</returns>
    Task<LocaleSlug[]> CurrentSlugsAsync(string kind, string slug, IReadOnlyList<string> locales, CancellationToken cancellationToken = default);
}
