-- Giá bán theo biến thể (bigint VND, BRD §4.4) và lịch sử đặt giá (chỉ ghi thêm). Giá độc lập với cấu phần chi phí.
ALTER TABLE product_variant
  ADD COLUMN price bigint CHECK (price BETWEEN 1 AND 1000000000000);  -- NULL = chưa đặt giá

CREATE TABLE product_variant_price (
  id         uuid        PRIMARY KEY,                                  -- UUIDv7 do ứng dụng sinh
  variant_id uuid        NOT NULL REFERENCES product_variant (id),
  price      bigint      NOT NULL CHECK (price BETWEEN 1 AND 1000000000000),
  changed_by text        NOT NULL,                                     -- sub của người đặt, hoặc 'system'
  changed_at timestamptz NOT NULL
);

CREATE INDEX product_variant_price_variant_idx ON product_variant_price (variant_id, changed_at);

-- Lịch sử giá chỉ ghi thêm: role app không sửa/xoá.
REVOKE UPDATE, DELETE, TRUNCATE ON product_variant_price FROM catalog_app;
