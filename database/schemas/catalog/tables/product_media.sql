-- Bảng product_media (migration 0018_product-media.sql): tham chiếu ảnh công khai (id MediaImage ở service content) theo sản phẩm/biến thể.
CREATE TABLE product_media (
  id         uuid    PRIMARY KEY,                                    -- UUIDv7 do ứng dụng sinh
  product_id uuid    NOT NULL REFERENCES product_gallery (product_id),
  variant_id uuid    REFERENCES product_variant (id),                 -- NULL = ảnh chung của sản phẩm
  media_id   uuid    NOT NULL,                                        -- id MediaImage ở service content
  position   integer NOT NULL CHECK (position >= 0)
);
CREATE INDEX product_media_product_idx ON product_media (product_id, position);
