using Microsoft.EntityFrameworkCore;
using Minibox.Catalog.Application.Abstractions;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Tìm trên <c>search_document</c>: SKU chính xác → tên chứa cụm tìm → gợi ý <c>similarity</c>, dùng GIN trigram.</summary>
/// <remarks>LINQ không biểu diễn được toán tử <c>%</c> dùng chỉ mục GIN (<c>similarity()</c> không dùng chỉ mục), nên dùng <c>SqlQuery</c> có tham số.</remarks>
/// <param name="db">DbContext của request.</param>
public sealed class SearchReadService(CatalogDbContext db) : ISearchReadService
{
    sealed class Row
    {
        public Guid VariantId { get; set; }
        public Guid ProductId { get; set; }
        public string Sku { get; set; } = "";
        public string Name { get; set; } = "";
        public string Match { get; set; } = "";
        public float Score { get; set; }
    }

    /// <inheritdoc/>
    public async Task<SearchHit[]> SearchAsync(string text, string locale, int limit, CancellationToken cancellationToken = default)
    {
        var rows = await db.Database.SqlQuery<Row>($"""
            WITH q AS (SELECT lower(unaccent({text})) AS n, upper(btrim({text})) AS sku)
            SELECT d.variant_id AS "VariantId", d.product_id AS "ProductId", d.sku AS "Sku", t.name AS "Name",
                   CASE WHEN d.sku = q.sku THEN 'sku'
                        WHEN d.name_norm LIKE '%' || replace(replace(replace(q.n, '\', '\'), '%', '\%'), '_', '\_') || '%' THEN 'text'
                        ELSE 'suggestion' END AS "Match",
                   similarity(d.name_norm, q.n) AS "Score"
            FROM search_document d
            CROSS JOIN q
            JOIN product_translation t ON t.product_id = d.product_id AND t.locale = d.locale
            WHERE d.locale = {locale}
              AND (d.sku = q.sku
                   OR d.name_norm LIKE '%' || replace(replace(replace(q.n, '\', '\'), '%', '\%'), '_', '\_') || '%'
                   OR d.name_norm % q.n)
            ORDER BY (d.sku = q.sku) DESC,
                     (d.name_norm LIKE '%' || replace(replace(replace(q.n, '\', '\'), '%', '\%'), '_', '\_') || '%') DESC,
                     similarity(d.name_norm, q.n) DESC, d.sku
            LIMIT {limit}
            """).ToListAsync(cancellationToken);
        return [.. rows.Select(r => new SearchHit(r.VariantId, r.ProductId, r.Sku, r.Name, r.Match, r.Score))];
    }
}
