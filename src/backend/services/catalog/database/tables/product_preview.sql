-- Bảng product_preview (migration 0018_product-media.sql): asset xem trước 3D ở catalog-preview, key preview/{sha256}.glb, không bao giờ là file in.
CREATE TABLE product_preview (
  id         uuid    PRIMARY KEY,                                    -- UUIDv7 do ứng dụng sinh
  product_id uuid    NOT NULL REFERENCES product_gallery (product_id),
  variant_id uuid    REFERENCES product_variant (id),
  sha256     text    NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  position   integer NOT NULL CHECK (position >= 0)
);
CREATE INDEX product_preview_product_idx ON product_preview (product_id, position);
