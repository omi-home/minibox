-- Bảng product_gallery (migration 0018_product-media.sql): gốc aggregate media của sản phẩm.
CREATE TABLE product_gallery (
  product_id uuid   PRIMARY KEY REFERENCES product (id),
  version    bigint NOT NULL DEFAULT 0
);
