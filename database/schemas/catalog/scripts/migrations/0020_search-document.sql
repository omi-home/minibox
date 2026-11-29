-- Bảng search_document (migration 0020_search-document.sql): chỉ chứa biến thể đang hoạt động của sản phẩm published, cập nhật cùng transaction với ghi Product (spec §7.2).
CREATE TABLE search_document (
  variant_id uuid NOT NULL REFERENCES product_variant (id),
  locale     text NOT NULL,
  product_id uuid NOT NULL REFERENCES product (id),
  sku        text NOT NULL,
  name_norm  text NOT NULL,                                          -- lower(unaccent(tên)) theo locale
  PRIMARY KEY (variant_id, locale)
);

CREATE INDEX search_document_product_idx ON search_document (product_id);
CREATE INDEX search_document_sku_idx ON search_document (sku);
CREATE INDEX search_document_name_trgm ON search_document USING gin (name_norm gin_trgm_ops);

-- Nạp sẵn cho sản phẩm đã published.
INSERT INTO search_document (variant_id, locale, product_id, sku, name_norm)
SELECT v.id, t.locale, p.id, v.sku, lower(unaccent(t.name))
FROM product p
JOIN product_variant v ON v.product_id = p.id AND v.active
JOIN product_translation t ON t.product_id = p.id
WHERE p.status = 'published';
