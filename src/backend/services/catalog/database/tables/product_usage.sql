-- Bảng product_usage (migration 0015_product-safety.sql): thông tin sử dụng/an toàn của sản phẩm theo locale.
CREATE TABLE product_usage (
  product_id uuid NOT NULL REFERENCES product (id),
  locale     text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
  text       text NOT NULL CHECK (length(text) BETWEEN 1 AND 10000),
  PRIMARY KEY (product_id, locale)
);
