-- Bảng product_variant (migration 0009_product-variant.sql, supply_method từ 0010_supply-method.sql).
CREATE TABLE product_variant (
  id            uuid      PRIMARY KEY,                              -- UUIDv7 do ứng dụng sinh
  product_id    uuid      NOT NULL REFERENCES product (id),
  sku           text      NOT NULL CHECK (sku ~ '^[A-Z0-9][A-Z0-9._-]{0,63}$'),
  tracking_mode text      NOT NULL CHECK (tracking_mode IN ('sku', 'lot', 'serial')),
  supply_method text      NOT NULL CHECK (supply_method IN ('stock_only', 'made_to_order', 'stock_then_make')),
  active        boolean   NOT NULL DEFAULT true,
  weight_grams  integer   CHECK (weight_grams > 0),
  length_mm     integer   CHECK (length_mm > 0),
  width_mm      integer   CHECK (width_mm > 0),
  height_mm     integer   CHECK (height_mm > 0),
  images        text[]    NOT NULL DEFAULT '{}' CHECK (cardinality(images) <= 20)
);

CREATE UNIQUE INDEX product_variant_sku ON product_variant (sku);
CREATE INDEX product_variant_product_idx ON product_variant (product_id);
