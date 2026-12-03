-- name: FindPublishedProductBySlug :one
-- Sản phẩm published có slug hiện hành ở một locale thuộc chuỗi fallback (locale đứng trước trong chuỗi thắng).
SELECT p.id
FROM product_translation t JOIN product p ON p.id = t.product_id
WHERE t.slug = @slug AND t.locale = ANY(@locales::text[]) AND p.status = 'published'
ORDER BY array_position(@locales::text[], t.locale)
LIMIT 1;

-- name: IsProductPublished :one
SELECT EXISTS (SELECT 1 FROM product WHERE id = $1 AND status = 'published');

-- name: ListRedirectSlugs :many
-- Slug hiện hành (thuộc locales) của đối tượng công khai loại @kind đổi khỏi @slug gần nhất; rỗng nếu @slug đang là slug hiện
-- hành của một đối tượng công khai cùng loại (ưu tiên slug hiện hành) hoặc không có trong lịch sử. Công khai: sản phẩm
-- published, danh mục/taxon chưa xóa.
WITH live AS (
  SELECT 'product'::text AS kind, t.product_id AS id, t.locale, t.slug
  FROM product_translation t JOIN product p ON p.id = t.product_id WHERE p.status = 'published'
  UNION ALL
  SELECT 'category'::text, t.category_id, t.locale, t.slug
  FROM category_translation t JOIN category c ON c.id = t.category_id WHERE c.archived_at IS NULL
  UNION ALL
  SELECT x.kind, t.taxon_id, t.locale, t.slug
  FROM taxon_translation t JOIN taxon x ON x.id = t.taxon_id WHERE x.archived_at IS NULL
), history AS (
  SELECT 'product'::text AS kind, h.product_id AS id, h.locale, h.slug, h.replaced_at FROM product_slug_history h
  UNION ALL
  SELECT 'category'::text, h.category_id, h.locale, h.slug, h.replaced_at FROM category_slug_history h
  UNION ALL
  SELECT x.kind, h.taxon_id, h.locale, h.slug, h.replaced_at FROM taxon_slug_history h JOIN taxon x ON x.id = h.taxon_id
), owner AS (
  SELECT h.id
  FROM history h
  WHERE h.kind = @kind::text AND h.slug = @slug::text AND h.locale = ANY(@locales::text[])
    AND EXISTS (SELECT 1 FROM live l WHERE l.kind = h.kind AND l.id = h.id)
    AND NOT EXISTS (SELECT 1 FROM live l WHERE l.kind = @kind::text AND l.slug = @slug::text AND l.locale = ANY(@locales::text[]))
  ORDER BY h.replaced_at DESC
  LIMIT 1
)
SELECT l.locale, l.slug
FROM live l JOIN owner o ON o.id = l.id
WHERE l.kind = @kind::text AND l.locale = ANY(@locales::text[]);

-- name: SearchCatalog :one
-- Tìm trên search_document (spec §7.2): SKU chính xác → tên chứa cụm tìm (bỏ dấu, lower) → gợi ý theo toán tử % (GIN trigram);
-- @text rỗng = chỉ lọc. Mọi bộ lọc nullable kết hợp AND; category_id gồm cả danh mục con chưa xóa (đệ quy). Hits đã sắp xếp và cắt @row_limit; facet đếm trên đúng tập đã lọc
-- (trước khi cắt). ponytail: facet đếm theo biến thể trên tập đã lọc (không phải facet rời từng chiều); tách chiều khi UI cần.
WITH RECURSIVE q AS (
  SELECT lower(unaccent(@text::text)) AS normalized, upper(btrim(@text::text)) AS sku
), subtree AS (
  SELECT c.id FROM category c WHERE c.id = sqlc.narg('category_id')::uuid
  UNION ALL
  SELECT c.id FROM category c JOIN subtree ON c.parent_id = subtree.id WHERE c.archived_at IS NULL
), m AS MATERIALIZED (
  SELECT d.variant_id, d.product_id, d.sku, t.name, t.slug, p.category_id, v.price,
         COALESCE(a.available, 0) > 0 AS in_stock,
         v.supply_method <> 'stock_only' AS needs_print,
         EXISTS (SELECT 1 FROM digital_file f WHERE f.product_id = d.product_id AND (f.variant_id IS NULL OR f.variant_id = d.variant_id)) AS has_file,
         COALESCE(s.sold_count, 0) AS sold, COALESCE(s.rating, 0) AS rating,
         d.sku = q.sku AS is_sku,
         d.name_norm LIKE '%' || replace(replace(replace(q.normalized, '\', '\\'), '%', '\%'), '_', '\_') || '%' AS is_text,
         similarity(d.name_norm, q.normalized) AS score
  FROM search_document d
  CROSS JOIN q
  JOIN product_translation t ON t.product_id = d.product_id AND t.locale = d.locale
  JOIN product p ON p.id = d.product_id
  JOIN product_variant v ON v.id = d.variant_id
  LEFT JOIN available_stock a ON a.variant_id = d.variant_id
  LEFT JOIN product_stats s ON s.product_id = d.product_id
  WHERE d.locale = @locale::text
    AND (q.normalized = '' OR d.sku = q.sku
         OR d.name_norm LIKE '%' || replace(replace(replace(q.normalized, '\', '\\'), '%', '\%'), '_', '\_') || '%'
         OR d.name_norm % q.normalized)
    AND (sqlc.narg('category_id')::uuid IS NULL OR p.category_id IN (SELECT id FROM subtree))
    AND (sqlc.narg('taxon_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM product_taxon x
           WHERE x.product_id = d.product_id AND x.taxon_id = sqlc.narg('taxon_id')::uuid))
    AND (sqlc.narg('min_price')::bigint IS NULL OR v.price >= sqlc.narg('min_price')::bigint)
    AND (sqlc.narg('max_price')::bigint IS NULL OR v.price <= sqlc.narg('max_price')::bigint)
    AND (sqlc.narg('attribute_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM product_attribute_value x
           WHERE x.product_id = d.product_id AND x.attribute_id = sqlc.narg('attribute_id')::uuid AND x.value = sqlc.narg('attribute_value')::text))
    AND (sqlc.narg('in_stock')::boolean IS NOT TRUE OR COALESCE(a.available, 0) > 0)
    AND (sqlc.narg('needs_print')::boolean IS NOT TRUE OR v.supply_method <> 'stock_only')
    AND (sqlc.narg('has_file')::boolean IS NOT TRUE OR EXISTS (SELECT 1 FROM digital_file f
           WHERE f.product_id = d.product_id AND (f.variant_id IS NULL OR f.variant_id = d.variant_id)))
), hits AS (
  SELECT m.*, row_number() OVER (ORDER BY is_sku DESC,
           CASE WHEN @sort::text = 'price_asc' THEN price END ASC,
           CASE WHEN @sort::text = 'price_desc' THEN price END DESC,
           CASE WHEN @sort::text = 'newest' THEN product_id END DESC,
           CASE WHEN @sort::text = 'bestseller' THEN sold END DESC,
           CASE WHEN @sort::text = 'rating' THEN rating END DESC,
           is_text DESC, score DESC, sku) AS rank
  FROM m
)
SELECT
  COALESCE((SELECT jsonb_agg(jsonb_build_object('variantId', h.variant_id, 'productId', h.product_id, 'sku', h.sku, 'name', h.name, 'slug', h.slug,
              'match', CASE WHEN h.is_sku THEN 'sku' WHEN h.is_text THEN 'text' ELSE 'suggestion' END, 'score', h.score, 'price', h.price)
              ORDER BY h.rank)
            FROM hits h WHERE h.rank <= @row_limit::integer), '[]')::jsonb AS hits,
  COALESCE((SELECT jsonb_agg(jsonb_build_object('categoryId', c.category_id, 'count', c.total) ORDER BY c.category_id)
            FROM (SELECT category_id, count(*) AS total FROM m GROUP BY category_id) c), '[]')::jsonb AS categories,
  COALESCE((SELECT jsonb_agg(jsonb_build_object('attributeId', x.attribute_id, 'value', x.value, 'count', x.total) ORDER BY x.attribute_id, x.value)
            FROM (SELECT v.attribute_id, v.value, count(*) AS total FROM m JOIN product_attribute_value v ON v.product_id = m.product_id
                  GROUP BY v.attribute_id, v.value) x), '[]')::jsonb AS attributes,
  (SELECT count(*) FILTER (WHERE in_stock) FROM m)::integer AS in_stock,
  (SELECT count(*) FILTER (WHERE needs_print) FROM m)::integer AS needs_print,
  (SELECT count(*) FILTER (WHERE has_file) FROM m)::integer AS has_file;

-- name: UpsertLocaleReplica :exec
INSERT INTO locale_replica (code, name, enabled, sort_order, fallback_code, updated_at)
VALUES (@code, @name, @enabled, @sort_order, sqlc.narg('fallback_code'), now())
ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, enabled = EXCLUDED.enabled, sort_order = EXCLUDED.sort_order,
  fallback_code = EXCLUDED.fallback_code, updated_at = EXCLUDED.updated_at;

-- name: ListPublicSlugs :many
-- Slug hiện hành ở mọi locale có bản dịch của đối tượng công khai loại @kind (sitemap, hreflang): sản phẩm published, danh mục và
-- taxon (collection/tag) chưa xóa. ponytail: trả hết một lần; chia trang khi số URL tiến gần giới hạn 50.000 của một sitemap.
SELECT t.product_id AS id, t.locale, t.slug
FROM product_translation t JOIN product p ON p.id = t.product_id
WHERE @kind::text = 'product' AND p.status = 'published'
UNION ALL
SELECT t.category_id, t.locale, t.slug
FROM category_translation t JOIN category c ON c.id = t.category_id
WHERE @kind::text = 'category' AND c.archived_at IS NULL
UNION ALL
SELECT t.taxon_id, t.locale, t.slug
FROM taxon_translation t JOIN taxon x ON x.id = t.taxon_id
WHERE x.kind = @kind::text AND x.archived_at IS NULL
ORDER BY 1, 2;
