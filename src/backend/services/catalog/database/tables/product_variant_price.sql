-- Bảng product_variant_price (migration 0011_variant-price.sql): lịch sử đặt giá, chỉ ghi thêm.
CREATE TABLE product_variant_price (
  id         uuid        PRIMARY KEY,                                  -- UUIDv7 do ứng dụng sinh
  variant_id uuid        NOT NULL REFERENCES product_variant (id),
  price      bigint      NOT NULL CHECK (price BETWEEN 1 AND 1000000000000),
  changed_by text        NOT NULL,                                     -- sub của người đặt, hoặc 'system'
  changed_at timestamptz NOT NULL
);

CREATE INDEX product_variant_price_variant_idx ON product_variant_price (variant_id, changed_at);
