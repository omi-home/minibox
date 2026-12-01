-- name: GetProductTypeForUpdate :one
-- Nhóm kèm tên, cảnh báo, bộ thuộc tính (jsonb theo thứ tự, nhãn sắp theo locale); chỉ khoá dòng product_type.
SELECT pt.id, pt.code, pt.sort_order, pt.archived_at, pt.version, pt.requires_safety_info,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', n.locale, 'label', n.name) ORDER BY n.locale)
                 FROM product_type_translation n WHERE n.product_type_id = pt.id), '[]')::jsonb AS names,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', w.locale, 'text', w.text) ORDER BY w.locale)
                 FROM product_type_warning w WHERE w.product_type_id = pt.id), '[]')::jsonb AS warnings,
       COALESCE((SELECT jsonb_agg(jsonb_build_object(
                   'id', a.id, 'code', a.code, 'dataType', a.data_type, 'unit', a.unit, 'required', a.required, 'variant', a.variant,
                   'labels', COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', l.locale, 'label', l.label) ORDER BY l.locale)
                                       FROM attribute_translation l WHERE l.attribute_id = a.id), '[]'),
                   'values', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', v.id, 'code', v.code,
                                         'labels', COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', vl.locale, 'label', vl.label) ORDER BY vl.locale)
                                                             FROM attribute_value_translation vl WHERE vl.attribute_value_id = v.id), '[]')) ORDER BY v.sort_order)
                                       FROM attribute_value v WHERE v.attribute_id = a.id), '[]')) ORDER BY a.sort_order)
                 FROM attribute a WHERE a.product_type_id = pt.id), '[]')::jsonb AS attributes
FROM product_type pt WHERE pt.id = $1 FOR UPDATE OF pt;

-- name: ListAllProductTypes :many
-- Như GetProductTypeForUpdate cho mọi nhóm (kể cả đã xóa), không khoá.
SELECT pt.id, pt.code, pt.sort_order, pt.archived_at, pt.version, pt.requires_safety_info,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', n.locale, 'label', n.name) ORDER BY n.locale)
                 FROM product_type_translation n WHERE n.product_type_id = pt.id), '[]')::jsonb AS names,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', w.locale, 'text', w.text) ORDER BY w.locale)
                 FROM product_type_warning w WHERE w.product_type_id = pt.id), '[]')::jsonb AS warnings,
       COALESCE((SELECT jsonb_agg(jsonb_build_object(
                   'id', a.id, 'code', a.code, 'dataType', a.data_type, 'unit', a.unit, 'required', a.required, 'variant', a.variant,
                   'labels', COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', l.locale, 'label', l.label) ORDER BY l.locale)
                                       FROM attribute_translation l WHERE l.attribute_id = a.id), '[]'),
                   'values', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', v.id, 'code', v.code,
                                         'labels', COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', vl.locale, 'label', vl.label) ORDER BY vl.locale)
                                                             FROM attribute_value_translation vl WHERE vl.attribute_value_id = v.id), '[]')) ORDER BY v.sort_order)
                                       FROM attribute_value v WHERE v.attribute_id = a.id), '[]')) ORDER BY a.sort_order)
                 FROM attribute a WHERE a.product_type_id = pt.id), '[]')::jsonb AS attributes
FROM product_type pt;

-- name: ProductTypeCodeTaken :one
SELECT EXISTS (SELECT 1 FROM product_type WHERE code = $1);

-- name: ListAttributeUsage :many
-- Cặp (thuộc tính, giá trị) không trùng mà sản phẩm hoặc biến thể đang dùng trên thuộc tính của nhóm.
SELECT DISTINCT used.attribute_id, used.value
FROM (SELECT pav.attribute_id, pav.value FROM product_attribute_value pav
      UNION ALL
      SELECT o.attribute_id, o.value FROM product_variant_option o) AS used
JOIN attribute a ON a.id = used.attribute_id
WHERE a.product_type_id = $1;

-- name: InsertProductType :exec
INSERT INTO product_type (id, code, sort_order, archived_at, version, requires_safety_info) VALUES ($1, $2, $3, $4, $5, $6);

-- name: UpdateProductType :execrows
UPDATE product_type SET sort_order = $2, archived_at = $3, requires_safety_info = $4, version = version + 1 WHERE id = $1 AND version = $5;

-- name: DeleteProductTypeTranslations :exec
DELETE FROM product_type_translation WHERE product_type_id = $1;

-- name: InsertProductTypeTranslation :exec
INSERT INTO product_type_translation (product_type_id, locale, name) VALUES ($1, $2, $3);

-- name: DeleteProductTypeWarnings :exec
DELETE FROM product_type_warning WHERE product_type_id = $1;

-- name: InsertProductTypeWarning :exec
INSERT INTO product_type_warning (product_type_id, locale, text) VALUES ($1, $2, $3);

-- name: DeleteAttributesExcept :exec
-- Bỏ thuộc tính không còn trong bộ mới (nhãn, giá trị cho phép xoá theo ON DELETE CASCADE; FK từ giá trị sản phẩm chặn nếu đang dùng).
DELETE FROM attribute WHERE product_type_id = @product_type_id AND NOT (id = ANY(@keep::uuid[]));

-- name: UpsertAttribute :exec
-- Mã thuộc tính không đổi theo id (aggregate khớp theo mã nên giữ id).
INSERT INTO attribute (id, product_type_id, code, data_type, unit, required, variant, sort_order) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (id) DO UPDATE SET data_type = EXCLUDED.data_type, unit = EXCLUDED.unit, required = EXCLUDED.required,
  variant = EXCLUDED.variant, sort_order = EXCLUDED.sort_order;

-- name: DeleteAttributeTranslations :exec
DELETE FROM attribute_translation WHERE attribute_id = $1;

-- name: InsertAttributeTranslation :exec
INSERT INTO attribute_translation (attribute_id, locale, label) VALUES ($1, $2, $3);

-- name: DeleteAttributeValuesExcept :exec
DELETE FROM attribute_value WHERE attribute_id = @attribute_id AND NOT (id = ANY(@keep::uuid[]));

-- name: UpsertAttributeValue :exec
INSERT INTO attribute_value (id, attribute_id, code, sort_order) VALUES ($1, $2, $3, $4)
ON CONFLICT (id) DO UPDATE SET sort_order = EXCLUDED.sort_order;

-- name: DeleteAttributeValueTranslations :exec
DELETE FROM attribute_value_translation WHERE attribute_value_id = $1;

-- name: InsertAttributeValueTranslation :exec
INSERT INTO attribute_value_translation (attribute_value_id, locale, label) VALUES ($1, $2, $3);
