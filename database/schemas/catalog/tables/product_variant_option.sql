-- Bảng product_variant_option (migration 0009_product-variant.sql).
CREATE TABLE product_variant_option (
  variant_id   uuid NOT NULL REFERENCES product_variant (id),
  attribute_id uuid NOT NULL REFERENCES attribute (id),
  value        text NOT NULL CHECK (length(value) BETWEEN 1 AND 50),
  PRIMARY KEY (variant_id, attribute_id)
);

CREATE INDEX product_variant_option_attribute_idx ON product_variant_option (attribute_id);
