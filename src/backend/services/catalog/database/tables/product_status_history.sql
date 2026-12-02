-- Bảng product_status_history (migration 0013_product-status.sql): lịch sử chuyển trạng thái, chỉ ghi thêm.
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
