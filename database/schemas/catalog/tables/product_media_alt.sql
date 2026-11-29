-- Bảng product_media_alt (migration 0018_product-media.sql): alt của ảnh theo locale.
CREATE TABLE product_media_alt (
  media_row_id uuid NOT NULL REFERENCES product_media (id) ON DELETE CASCADE,
  locale       text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
  text         text NOT NULL CHECK (length(text) BETWEEN 1 AND 300),
  PRIMARY KEY (media_row_id, locale)
);
