-- name: GetProductForUpdate :one
-- Sản phẩm kèm bảng con dạng jsonb (bản dịch theo locale, biến thể theo id = thứ tự tạo, tuyên bố theo thứ tự); submitter là người
-- của lần chuyển sang in_review gần nhất. Chỉ khoá dòng product.
SELECT p.id, p.product_type_id, p.category_id, p.status, p.version,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', t.locale, 'name', t.name, 'description', t.description, 'slug', t.slug,
                                                     'seoTitle', t.seo_title, 'seoDescription', t.seo_description) ORDER BY t.locale)
                 FROM product_translation t WHERE t.product_id = p.id), '[]')::jsonb AS translations,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', h.locale, 'slug', h.slug, 'replacedAt', h.replaced_at) ORDER BY h.replaced_at, h.locale, h.slug)
                 FROM product_slug_history h WHERE h.product_id = p.id), '[]')::jsonb AS slug_history,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('attributeId', v.attribute_id, 'value', v.value) ORDER BY v.attribute_id, v.value)
                 FROM product_attribute_value v WHERE v.product_id = p.id), '[]')::jsonb AS attribute_values,
       COALESCE((SELECT jsonb_agg(x.taxon_id ORDER BY x.taxon_id) FROM product_taxon x WHERE x.product_id = p.id), '[]')::jsonb AS taxon_ids,
       COALESCE((SELECT jsonb_agg(jsonb_build_object(
                   'id', v.id, 'sku', v.sku, 'trackingMode', v.tracking_mode, 'supplyMethod', v.supply_method, 'active', v.active,
                   'weightGrams', v.weight_grams, 'lengthMm', v.length_mm, 'widthMm', v.width_mm, 'heightMm', v.height_mm,
                   'images', to_jsonb(v.images), 'price', v.price,
                   'options', COALESCE((SELECT jsonb_agg(jsonb_build_object('attributeId', o.attribute_id, 'value', o.value) ORDER BY o.attribute_id)
                                        FROM product_variant_option o WHERE o.variant_id = v.id), '[]'),
                   'cost', (SELECT jsonb_build_object('material', c.material, 'machine', c.machine, 'labor', c.labor, 'parts', c.parts,
                                                      'postProcessing', c.post_processing, 'waste', c.waste, 'packaging', c.packaging)
                            FROM product_variant_cost c WHERE c.variant_id = v.id)) ORDER BY v.id)
                 FROM product_variant v WHERE v.product_id = p.id), '[]')::jsonb AS variants,
       COALESCE((SELECT h.actor FROM product_status_history h WHERE h.product_id = p.id AND h.to_status = 'in_review'
                 ORDER BY h.changed_at DESC, h.id DESC LIMIT 1), '')::text AS submitter,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', u.locale, 'text', u.text) ORDER BY u.locale)
                 FROM product_usage u WHERE u.product_id = p.id), '[]')::jsonb AS usage,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('kind', c.kind, 'evidenceUploadId', c.evidence_upload_id,
                   'statements', COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', s.locale, 'text', s.statement) ORDER BY s.locale)
                                           FROM product_safety_claim_translation s WHERE s.claim_id = c.id), '[]')) ORDER BY c.sort_order)
                 FROM product_safety_claim c WHERE c.product_id = p.id), '[]')::jsonb AS claims
FROM product p WHERE p.id = $1 FOR UPDATE OF p;

-- name: ProductSlugTaken :one
-- Có khoá "locale slug" nào trong @keys đã được sản phẩm khác dùng (slug và locale không chứa khoảng trắng nên khoá không nhập nhằng).
SELECT EXISTS (SELECT 1 FROM product_translation WHERE product_id <> @product_id AND locale || ' ' || slug = ANY(@keys::text[]));

-- name: SKUTaken :one
SELECT EXISTS (SELECT 1 FROM product_variant WHERE sku = @sku AND id <> @variant_id);

-- name: InsertProduct :exec
INSERT INTO product (id, product_type_id, category_id, status, version) VALUES ($1, $2, $3, $4, $5);

-- name: UpdateProduct :execrows
UPDATE product SET product_type_id = $2, category_id = $3, status = $4, version = version + 1 WHERE id = $1 AND version = $5;

-- name: DeleteProductTranslations :exec
DELETE FROM product_translation WHERE product_id = $1;

-- name: InsertProductTranslation :exec
INSERT INTO product_translation (product_id, locale, name, description, slug, seo_title, seo_description) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: DeleteProductSlugHistory :exec
DELETE FROM product_slug_history WHERE product_id = $1;

-- name: InsertProductSlugHistory :exec
INSERT INTO product_slug_history (product_id, locale, slug, replaced_at) VALUES ($1, $2, $3, $4);

-- name: DeleteProductAttributeValues :exec
DELETE FROM product_attribute_value WHERE product_id = $1;

-- name: InsertProductAttributeValue :exec
INSERT INTO product_attribute_value (product_id, attribute_id, value) VALUES ($1, $2, $3);

-- name: DeleteProductTaxa :exec
DELETE FROM product_taxon WHERE product_id = $1;

-- name: InsertProductTaxon :exec
INSERT INTO product_taxon (product_id, taxon_id) VALUES ($1, $2);

-- name: UpsertProductVariant :exec
-- SKU và tổ hợp không đổi sau khi tạo; phần còn lại cập nhật theo aggregate.
INSERT INTO product_variant (id, product_id, sku, tracking_mode, active, weight_grams, length_mm, width_mm, height_mm, images, supply_method, price)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (id) DO UPDATE SET tracking_mode = EXCLUDED.tracking_mode, active = EXCLUDED.active, weight_grams = EXCLUDED.weight_grams,
  length_mm = EXCLUDED.length_mm, width_mm = EXCLUDED.width_mm, height_mm = EXCLUDED.height_mm, images = EXCLUDED.images,
  supply_method = EXCLUDED.supply_method, price = EXCLUDED.price;

-- name: InsertVariantOption :exec
INSERT INTO product_variant_option (variant_id, attribute_id, value) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: UpsertVariantCost :exec
INSERT INTO product_variant_cost (variant_id, material, machine, labor, parts, post_processing, waste, packaging) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (variant_id) DO UPDATE SET material = EXCLUDED.material, machine = EXCLUDED.machine, labor = EXCLUDED.labor, parts = EXCLUDED.parts,
  post_processing = EXCLUDED.post_processing, waste = EXCLUDED.waste, packaging = EXCLUDED.packaging;

-- name: InsertVariantPrice :exec
INSERT INTO product_variant_price (id, variant_id, price, changed_by, changed_at) VALUES ($1, $2, $3, $4, $5);

-- name: InsertStatusChange :exec
INSERT INTO product_status_history (id, product_id, from_status, to_status, actor, reason, changed_at) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: DeleteProductUsage :exec
DELETE FROM product_usage WHERE product_id = $1;

-- name: InsertProductUsage :exec
INSERT INTO product_usage (product_id, locale, text) VALUES ($1, $2, $3);

-- name: DeleteProductClaims :exec
-- Nội dung theo locale xoá theo ON DELETE CASCADE.
DELETE FROM product_safety_claim WHERE product_id = $1;

-- name: InsertProductClaim :exec
INSERT INTO product_safety_claim (id, product_id, sort_order, kind, evidence_upload_id) VALUES ($1, $2, $3, $4, $5);

-- name: InsertProductClaimTranslation :exec
INSERT INTO product_safety_claim_translation (claim_id, locale, statement) VALUES ($1, $2, $3);

-- name: DeleteSearchDocuments :exec
DELETE FROM search_document WHERE product_id = $1;

-- name: InsertSearchDocuments :exec
-- search_document chỉ có biến thể đang bán của sản phẩm published, cập nhật cùng transaction với sản phẩm (ac244_4).
INSERT INTO search_document (variant_id, locale, product_id, sku, name_norm)
SELECT v.id, t.locale, p.id, v.sku, lower(unaccent(t.name))
FROM product p
JOIN product_variant v ON v.product_id = p.id AND v.active
JOIN product_translation t ON t.product_id = p.id
WHERE p.id = $1 AND p.status = 'published';

-- name: CountActiveTaxa :one
SELECT count(*) FROM taxon WHERE kind = @kind AND archived_at IS NULL AND id = ANY(@ids::uuid[]);

-- name: TaxaOfKind :many
SELECT id FROM taxon WHERE kind = @kind AND id = ANY(@ids::uuid[]);

-- name: CountReadyEvidence :one
SELECT count(*) FROM file_upload WHERE id = ANY(@ids::uuid[]) AND purpose = 'evidence' AND status = 'ready';

-- name: ProductHasMedia :one
SELECT EXISTS (SELECT 1 FROM product_media WHERE product_id = $1);

-- name: ListFileRightsBlockers :many
-- File số của sản phẩm thiếu hồ sơ quyền để bán: chưa có nguồn; hoặc nguồn bên thứ ba thiếu bằng chứng, không có quyền in để bán,
-- hết hạn trước @today, hay có giấy phép bán kèm file mà nguồn không cho phân phối file (như DigitalFile.PublishBlocker của bản .NET).
SELECT f.id
FROM digital_file f
LEFT JOIN file_source s ON s.file_id = f.id
LEFT JOIN file_sale_license l ON l.file_id = f.id
WHERE f.product_id = @product_id
  AND (s.file_id IS NULL
       OR s.kind <> 'own' AND (s.evidence_upload_id IS NULL OR NOT s.print_for_sale OR s.valid_until < @today::date
                               OR l.file_id IS NOT NULL AND NOT s.distribute_file))
ORDER BY f.created_at, f.id;

-- name: GetProductDetail :one
-- Chi tiết quản trị: giá trị thuộc tính gom theo thuộc tính theo thứ tự trong nhóm (giá trị sắp theo mã), tổ hợp biến thể theo thứ
-- tự thuộc tính.
SELECT p.id, p.product_type_id, p.category_id, p.status, p.version,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', t.locale, 'name', t.name, 'description', t.description, 'slug', t.slug,
                                                     'seoTitle', t.seo_title, 'seoDescription', t.seo_description) ORDER BY t.locale)
                 FROM product_translation t WHERE t.product_id = p.id), '[]')::jsonb AS translations,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('code', a.code,
                   'values', (SELECT jsonb_agg(v.value ORDER BY v.value COLLATE "C") FROM product_attribute_value v
                              WHERE v.product_id = p.id AND v.attribute_id = a.id)) ORDER BY a.sort_order)
                 FROM attribute a
                 WHERE a.product_type_id = p.product_type_id
                   AND EXISTS (SELECT 1 FROM product_attribute_value v WHERE v.product_id = p.id AND v.attribute_id = a.id)), '[]')::jsonb AS attributes,
       COALESCE((SELECT jsonb_agg(x.taxon_id ORDER BY x.taxon_id) FROM product_taxon x WHERE x.product_id = p.id), '[]')::jsonb AS taxon_ids,
       COALESCE((SELECT jsonb_agg(jsonb_build_object(
                   'id', v.id, 'sku', v.sku, 'trackingMode', v.tracking_mode, 'supplyMethod', v.supply_method, 'active', v.active,
                   'weightGrams', v.weight_grams, 'lengthMm', v.length_mm, 'widthMm', v.width_mm, 'heightMm', v.height_mm,
                   'images', to_jsonb(v.images), 'price', v.price,
                   'options', COALESCE((SELECT jsonb_agg(jsonb_build_object('code', a.code, 'value', o.value) ORDER BY a.sort_order)
                                        FROM product_variant_option o JOIN attribute a ON a.id = o.attribute_id WHERE o.variant_id = v.id), '[]'))
                   ORDER BY v.id)
                 FROM product_variant v WHERE v.product_id = p.id), '[]')::jsonb AS variants
FROM product p WHERE p.id = $1;

-- name: GetStatusHistory :one
SELECT COALESCE((SELECT jsonb_agg(jsonb_build_object('fromStatus', h.from_status, 'toStatus', h.to_status, 'actor', h.actor, 'reason', h.reason,
                                                     'changedAt', h.changed_at) ORDER BY h.changed_at, h.id)
                 FROM product_status_history h WHERE h.product_id = p.id), '[]')::jsonb AS history
FROM product p WHERE p.id = $1;

-- name: GetPriceHistory :one
SELECT COALESCE((SELECT jsonb_agg(jsonb_build_object('price', h.price, 'changedBy', h.changed_by, 'changedAt', h.changed_at)
                                  ORDER BY h.changed_at DESC, h.id DESC)
                 FROM product_variant_price h WHERE h.variant_id = v.id), '[]')::jsonb AS history
FROM product_variant v WHERE v.id = @variant_id AND v.product_id = @product_id;

-- name: GetVariantCost :one
SELECT c.material, c.machine, c.labor, c.parts, c.post_processing, c.waste, c.packaging
FROM product_variant v LEFT JOIN product_variant_cost c ON c.variant_id = v.id
WHERE v.id = @variant_id AND v.product_id = @product_id;

-- name: GetVariantSKU :one
SELECT sku FROM product_variant WHERE id = @variant_id AND product_id = @product_id;

-- name: ListPublicPrices :many
SELECT v.id, v.price::bigint AS price
FROM product_variant v JOIN product p ON p.id = v.product_id
WHERE v.id = ANY(@ids::uuid[]) AND v.active AND v.price IS NOT NULL AND p.status = 'published'
ORDER BY v.id;

-- name: GetPublicSupply :one
SELECT v.supply_method, COALESCE(s.available, 0)::integer AS available
FROM product_variant v JOIN product p ON p.id = v.product_id LEFT JOIN available_stock s ON s.variant_id = v.id
WHERE v.id = $1 AND v.active AND p.status = 'published';

-- name: GetProductSafety :one
-- Hồ sơ an toàn quản trị: cờ và cảnh báo của nhóm, thông tin sử dụng, tuyên bố theo thứ tự.
SELECT pt.requires_safety_info,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', w.locale, 'text', w.text) ORDER BY w.locale)
                 FROM product_type_warning w WHERE w.product_type_id = pt.id), '[]')::jsonb AS warnings,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', u.locale, 'text', u.text) ORDER BY u.locale)
                 FROM product_usage u WHERE u.product_id = p.id), '[]')::jsonb AS usage,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('kind', c.kind, 'evidenceUploadId', c.evidence_upload_id,
                   'statements', COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', s.locale, 'text', s.statement) ORDER BY s.locale)
                                           FROM product_safety_claim_translation s WHERE s.claim_id = c.id), '[]')) ORDER BY c.sort_order)
                 FROM product_safety_claim c WHERE c.product_id = p.id), '[]')::jsonb AS claims
FROM product p JOIN product_type pt ON pt.id = p.product_type_id
WHERE p.id = $1;

-- name: ListVariantPrices :many
SELECT id, sku, price FROM product_variant WHERE product_id = $1;
