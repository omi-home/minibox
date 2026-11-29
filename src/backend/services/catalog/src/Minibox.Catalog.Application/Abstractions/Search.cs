namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Cách sắp xếp kết quả tìm kiếm (SKU khớp chính xác luôn đứng đầu).</summary>
public static class SearchSorts
{
    /// <summary>Độ liên quan (mặc định).</summary>
    public const string Relevance = "relevance";

    /// <summary>Giá tăng dần.</summary>
    public const string PriceAsc = "price_asc";

    /// <summary>Giá giảm dần.</summary>
    public const string PriceDesc = "price_desc";

    /// <summary>Mới nhất (UUIDv7 của sản phẩm).</summary>
    public const string Newest = "newest";

    /// <summary>Bán chạy (<c>product_stats.sold_count</c>, mặc định 0).</summary>
    public const string Bestseller = "bestseller";

    /// <summary>Đánh giá cao (<c>product_stats.rating</c>, mặc định 0).</summary>
    public const string Rating = "rating";

    /// <summary>Mọi giá trị hợp lệ.</summary>
    public static readonly IReadOnlyList<string> All = [Relevance, PriceAsc, PriceDesc, Newest, Bestseller, Rating];
}

/// <summary>Cách một kết quả khớp.</summary>
public static class SearchMatches
{
    /// <summary>SKU khớp chính xác.</summary>
    public const string Sku = "sku";

    /// <summary>Tên chứa cụm tìm (hoặc không có cụm tìm: duyệt danh mục).</summary>
    public const string Text = "text";

    /// <summary>Gần đúng theo <c>similarity</c>.</summary>
    public const string Suggestion = "suggestion";
}

/// <summary>Điều kiện tìm; mọi bộ lọc là tuỳ chọn và kết hợp bằng AND.</summary>
/// <param name="Text">Cụm tìm (có/không dấu, hoa/thường); rỗng = chỉ lọc (trang danh mục).</param>
/// <param name="Locale">Ngôn ngữ của tên.</param>
/// <param name="Limit">Số kết quả tối đa.</param>
/// <param name="CategoryId">Danh mục.</param>
/// <param name="MinPrice">Giá tối thiểu (đồng).</param>
/// <param name="MaxPrice">Giá tối đa (đồng).</param>
/// <param name="AttributeId">Thuộc tính lọc (đi cùng <paramref name="AttributeValue"/>).</param>
/// <param name="AttributeValue">Giá trị thuộc tính.</param>
/// <param name="InStock"><c>true</c> = còn hàng có sẵn.</param>
/// <param name="NeedsPrint"><c>true</c> = cần in (làm theo đơn hoặc có sẵn rồi mới làm).</param>
/// <param name="HasFile"><c>true</c> = có file số.</param>
/// <param name="Sort">Một trong <see cref="SearchSorts"/>.</param>
public sealed record SearchCriteria(string Text, string Locale = "vi", int Limit = 20, Guid? CategoryId = null, long? MinPrice = null, long? MaxPrice = null,
    Guid? AttributeId = null, string? AttributeValue = null, bool? InStock = null, bool? NeedsPrint = null, bool? HasFile = null, string Sort = SearchSorts.Relevance);

/// <summary>Một kết quả tìm kiếm: biến thể đang bán.</summary>
/// <param name="VariantId">Biến thể.</param>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Sku">SKU.</param>
/// <param name="Name">Tên theo locale tìm.</param>
/// <param name="Match">Một trong <see cref="SearchMatches"/>.</param>
/// <param name="Score">Độ giống tên 0..1.</param>
/// <param name="Price">Giá hiện hành (đồng).</param>
public sealed record SearchHit(Guid VariantId, Guid ProductId, string Sku, string Name, string Match, float Score, long? Price);

/// <summary>Số biến thể theo danh mục trong tập kết quả (đã áp mọi bộ lọc).</summary>
/// <param name="CategoryId">Danh mục.</param>
/// <param name="Count">Số biến thể.</param>
public sealed record CategoryFacet(Guid CategoryId, int Count);

/// <summary>Số biến thể theo giá trị thuộc tính.</summary>
/// <param name="AttributeId">Thuộc tính.</param>
/// <param name="Value">Giá trị.</param>
/// <param name="Count">Số biến thể.</param>
public sealed record AttributeFacet(Guid AttributeId, string Value, int Count);

/// <summary>Số biến thể thoả từng cờ.</summary>
/// <param name="InStock">Còn hàng có sẵn.</param>
/// <param name="NeedsPrint">Cần in.</param>
/// <param name="HasFile">Có file số.</param>
public sealed record FlagFacets(int InStock, int NeedsPrint, int HasFile);

/// <summary>Facet đếm trên đúng tập kết quả (trước khi cắt <see cref="SearchCriteria.Limit"/>).</summary>
/// <param name="Categories">Theo danh mục.</param>
/// <param name="Attributes">Theo giá trị thuộc tính.</param>
/// <param name="Flags">Theo cờ.</param>
public sealed record SearchFacets(CategoryFacet[] Categories, AttributeFacet[] Attributes, FlagFacets Flags);

/// <summary>Kết quả tìm kiếm.</summary>
/// <param name="Hits">Kết quả đã sắp xếp, tối đa <see cref="SearchCriteria.Limit"/>.</param>
/// <param name="Facets">Facet.</param>
public sealed record SearchResult(SearchHit[] Hits, SearchFacets Facets);

/// <summary>Port tìm kiếm trên <c>search_document</c> (spec §7.2).</summary>
public interface ISearchReadService
{
    /// <summary>SKU chính xác trước → tên chứa cụm tìm → gợi ý theo <c>similarity</c>; lọc, sắp xếp và facet bằng SQL.</summary>
    /// <param name="criteria">Điều kiện.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Kết quả; chỉ biến thể đang hoạt động của sản phẩm <c>published</c>.</returns>
    Task<SearchResult> SearchAsync(SearchCriteria criteria, CancellationToken cancellationToken = default);
}
