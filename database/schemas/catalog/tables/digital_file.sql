-- Bảng digital_file (migration 0016_digital-file.sql): file số liên kết sản phẩm/biến thể.
CREATE TABLE digital_file (
  id         uuid        PRIMARY KEY,                                -- UUIDv7 do ứng dụng sinh
  product_id uuid        NOT NULL REFERENCES product (id),
  variant_id uuid        REFERENCES product_variant (id),             -- NULL = dùng cho cả sản phẩm
  name       text        NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  created_at timestamptz NOT NULL,
  version    bigint      NOT NULL DEFAULT 0
);

CREATE INDEX digital_file_product_idx ON digital_file (product_id);
