using Microsoft.EntityFrameworkCore;
using Minibox.Catalog.Application.Abstractions;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Tìm trên <c>search_document</c>: SKU chính xác → tên chứa cụm tìm → gợi ý <c>similarity</c> (GIN trigram); lọc, sắp xếp và facet trong một câu SQL.</summary>
/// <remarks>LINQ không biểu diễn được toán tử <c>%</c> dùng chỉ mục GIN (<c>similarity()</c> không dùng chỉ mục) và union facet, nên dùng <c>SqlQuery</c> có tham số.
/// ponytail: facet đếm trên tập đã lọc theo biến thể (không phải facet rời từng chiều); tách chiều khi UI cần.</remarks>
/// <param name="db">DbContext của request.</param>
public sealed class SearchReadService(CatalogDbContext db) : ISearchReadService
{
    sealed class Row
    {
        public string Kind { get; set; } = "";
        public long Rank { get; set; }
        public Guid? VariantId { get; set; }
        public Guid? ProductId { get; set; }
        public string? Sku { get; set; }
        public string? Name { get; set; }
        public string? Match { get; set; }
        public float Score { get; set; }
        public long? Price { get; set; }
        public string? FacetKey { get; set; }
        public int FacetCount { get; set; }
    }

    /// <inheritdoc/>
    public async Task<SearchResult> SearchAsync(SearchCriteria c, CancellationToken cancellationToken = default)
    {
        var (text, locale, limit, sort) = (c.Text, c.Locale, c.Limit, c.Sort);
        var rows = await db.Database.SqlQuery<Row>($"""
            WITH q AS (SELECT lower(unaccent({text})) AS n, upper(btrim({text})) AS sku),
            m AS MATERIALIZED (
              SELECT d.variant_id, d.product_id, d.sku, t.name, p.category_id, v.price,
                     coalesce(a.available, 0) > 0 AS in_stock,
                     v.supply_method <> 'stock_only' AS needs_print,
                     EXISTS (SELECT 1 FROM digital_file f WHERE f.product_id = d.product_id AND (f.variant_id IS NULL OR f.variant_id = d.variant_id)) AS has_file,
                     coalesce(s.sold_count, 0) AS sold, coalesce(s.rating, 0) AS rating,
                     d.sku = q.sku AS is_sku,
                     d.name_norm LIKE '%' || replace(replace(replace(q.n, '\', '\\'), '%', '\%'), '_', '\_') || '%' AS is_text,
                     similarity(d.name_norm, q.n) AS score
              FROM search_document d
              CROSS JOIN q
              JOIN product_translation t ON t.product_id = d.product_id AND t.locale = d.locale
              JOIN product p ON p.id = d.product_id
              JOIN product_variant v ON v.id = d.variant_id
              LEFT JOIN available_stock a ON a.variant_id = d.variant_id
              LEFT JOIN product_stats s ON s.product_id = d.product_id
              WHERE d.locale = {locale}
                AND (q.n = '' OR d.sku = q.sku
                     OR d.name_norm LIKE '%' || replace(replace(replace(q.n, '\', '\\'), '%', '\%'), '_', '\_') || '%'
                     OR d.name_norm % q.n)
                AND ({c.CategoryId}::uuid IS NULL OR p.category_id = {c.CategoryId}::uuid)
                AND ({c.MinPrice}::bigint IS NULL OR v.price >= {c.MinPrice}::bigint)
                AND ({c.MaxPrice}::bigint IS NULL OR v.price <= {c.MaxPrice}::bigint)
                AND ({c.AttributeId}::uuid IS NULL OR EXISTS (SELECT 1 FROM product_attribute_value x
                       WHERE x.product_id = d.product_id AND x.attribute_id = {c.AttributeId}::uuid AND x.value = {c.AttributeValue}))
                AND ({c.InStock}::boolean IS NOT TRUE OR coalesce(a.available, 0) > 0)
                AND ({c.NeedsPrint}::boolean IS NOT TRUE OR v.supply_method <> 'stock_only')
                AND ({c.HasFile}::boolean IS NOT TRUE OR EXISTS (SELECT 1 FROM digital_file f
                       WHERE f.product_id = d.product_id AND (f.variant_id IS NULL OR f.variant_id = d.variant_id)))
            ),
            hits AS (
              SELECT m.*, row_number() OVER (ORDER BY is_sku DESC,
                       CASE WHEN {sort} = 'price_asc' THEN price END ASC,
                       CASE WHEN {sort} = 'price_desc' THEN price END DESC,
                       CASE WHEN {sort} = 'newest' THEN product_id END DESC,
                       CASE WHEN {sort} = 'bestseller' THEN sold END DESC,
                       CASE WHEN {sort} = 'rating' THEN rating END DESC,
                       is_text DESC, score DESC, sku) AS rk
              FROM m
            )
            SELECT * FROM (
              SELECT 'hit' AS "Kind", rk AS "Rank", variant_id AS "VariantId", product_id AS "ProductId", sku AS "Sku", name AS "Name",
                     CASE WHEN is_sku THEN 'sku' WHEN is_text THEN 'text' ELSE 'suggestion' END AS "Match",
                     score::real AS "Score", price AS "Price", NULL::text AS "FacetKey", 0 AS "FacetCount"
              FROM hits WHERE rk <= {limit}
              UNION ALL
              SELECT 'facet', 0, NULL, NULL, NULL, NULL, NULL, 0::real, NULL, 'category:' || category_id, count(*)::int FROM m GROUP BY category_id
              UNION ALL
              SELECT 'facet', 0, NULL, NULL, NULL, NULL, NULL, 0::real, NULL, 'attr:' || x.attribute_id || ':' || x.value, count(*)::int
              FROM m JOIN product_attribute_value x ON x.product_id = m.product_id GROUP BY x.attribute_id, x.value
              UNION ALL
              SELECT 'facet', 0, NULL, NULL, NULL, NULL, NULL, 0::real, NULL, 'flag:in_stock', (count(*) FILTER (WHERE in_stock))::int FROM m
              UNION ALL
              SELECT 'facet', 0, NULL, NULL, NULL, NULL, NULL, 0::real, NULL, 'flag:needs_print', (count(*) FILTER (WHERE needs_print))::int FROM m
              UNION ALL
              SELECT 'facet', 0, NULL, NULL, NULL, NULL, NULL, 0::real, NULL, 'flag:has_file', (count(*) FILTER (WHERE has_file))::int FROM m
            ) r
            """).ToListAsync(cancellationToken);

        var hits = rows.Where(r => r.Kind == "hit").OrderBy(r => r.Rank)
            .Select(r => new SearchHit(r.VariantId!.Value, r.ProductId!.Value, r.Sku!, r.Name!, r.Match!, r.Score, r.Price)).ToArray();
        var facets = rows.Where(r => r.Kind == "facet").ToList();
        int Flag(string key) => facets.Where(f => f.FacetKey == key).Select(f => f.FacetCount).SingleOrDefault();
        return new SearchResult(hits, new SearchFacets(
            [.. facets.Where(f => f.FacetKey!.StartsWith("category:")).Select(f => new CategoryFacet(Guid.Parse(f.FacetKey![9..]), f.FacetCount))],
            [.. facets.Where(f => f.FacetKey!.StartsWith("attr:")).Select(f => new AttributeFacet(Guid.Parse(f.FacetKey![5..41]), f.FacetKey![42..], f.FacetCount))],
            new FlagFacets(Flag("flag:in_stock"), Flag("flag:needs_print"), Flag("flag:has_file"))));
    }
}
