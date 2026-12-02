-- Bảng product_safety_claim (migration 0015_product-safety.sql): tuyên bố an toàn thủy sinh/vật liệu, luôn có tệp căn cứ.
CREATE TABLE product_safety_claim (
  id                 uuid    PRIMARY KEY,                             -- UUIDv7 do ứng dụng sinh
  product_id         uuid    NOT NULL REFERENCES product (id),
  sort_order         integer NOT NULL,
  kind               text    NOT NULL CHECK (kind IN ('aquatic_safety', 'material')),
  evidence_upload_id uuid    NOT NULL REFERENCES file_upload (id)    -- tuyên bố không lưu được nếu thiếu tệp căn cứ
);

CREATE INDEX product_safety_claim_product_idx ON product_safety_claim (product_id);
