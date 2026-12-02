-- Máy trạng thái xuất bản sản phẩm (BRD BR-CAT-05) và lịch sử chuyển trạng thái (chỉ ghi thêm).
ALTER TABLE product DROP CONSTRAINT product_status_check;
ALTER TABLE product ADD CONSTRAINT product_status_check
  CHECK (status IN ('draft', 'in_review', 'published', 'rejected', 'paused', 'archived'));

CREATE TABLE product_status_history (
  id          uuid        PRIMARY KEY,                               -- UUIDv7 do ứng dụng sinh
  product_id  uuid        NOT NULL REFERENCES product (id),
  from_status text        NOT NULL,
  to_status   text        NOT NULL,
  actor       text        NOT NULL,                                  -- sub của người thực hiện
  reason      text        CHECK (char_length(reason) <= 1000),
  changed_at  timestamptz NOT NULL
);

CREATE INDEX product_status_history_product_idx ON product_status_history (product_id, changed_at);

-- Lịch sử chỉ ghi thêm: role app không sửa/xoá.
REVOKE UPDATE, DELETE, TRUNCATE ON product_status_history FROM catalog_app;
