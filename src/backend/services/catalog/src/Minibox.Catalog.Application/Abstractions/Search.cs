namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Một kết quả tìm kiếm: biến thể đang bán.</summary>
/// <param name="VariantId">Biến thể.</param>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Sku">SKU.</param>
/// <param name="Name">Tên theo locale tìm.</param>
/// <param name="Match"><c>sku</c> (khớp SKU chính xác), <c>text</c> (tên chứa cụm tìm) hoặc <c>suggestion</c> (gần đúng theo <c>similarity</c>).</param>
/// <param name="Score">Độ giống tên 0..1.</param>
public sealed record SearchHit(Guid VariantId, Guid ProductId, string Sku, string Name, string Match, float Score);

/// <summary>Port tìm kiếm trên <c>search_document</c> (spec §7.2).</summary>
public interface ISearchReadService
{
    /// <summary>SKU chính xác trước → tên chuẩn hoá chứa cụm tìm → gợi ý theo <c>similarity</c>.</summary>
    /// <param name="text">Cụm tìm (có/không dấu, hoa/thường).</param>
    /// <param name="locale">Ngôn ngữ của tên.</param>
    /// <param name="limit">Số kết quả tối đa.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Kết quả theo thứ tự trên; chỉ biến thể đang hoạt động của sản phẩm <c>published</c>.</returns>
    Task<SearchHit[]> SearchAsync(string text, string locale, int limit, CancellationToken cancellationToken = default);
}
