-- Bảng product_safety_claim_translation (migration 0015_product-safety.sql): nội dung tuyên bố theo locale.
CREATE TABLE product_safety_claim_translation (
  claim_id  uuid NOT NULL REFERENCES product_safety_claim (id) ON DELETE CASCADE,
  locale    text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
  statement text NOT NULL CHECK (length(statement) BETWEEN 1 AND 1000),
  PRIMARY KEY (claim_id, locale)
);
