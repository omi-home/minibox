-- Bảng product_type_warning (migration 0015_product-safety.sql): cảnh báo an toàn của nhóm theo locale.
CREATE TABLE product_type_warning (
  product_type_id uuid NOT NULL REFERENCES product_type (id),
  locale          text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
  text            text NOT NULL CHECK (length(text) BETWEEN 1 AND 2000),
  PRIMARY KEY (product_type_id, locale)
);
