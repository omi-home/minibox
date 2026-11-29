-- Bảng product_revision (migration 0019_product-revision.sql): bản sửa chờ duyệt của sản phẩm đang bán (giá, thông tin an toàn); bản published giữ nguyên tới khi duyệt.
CREATE TABLE product_revision (
  id            uuid        PRIMARY KEY,                                -- UUIDv7 do ứng dụng sinh
  product_id    uuid        NOT NULL REFERENCES product (id),
  status        text        NOT NULL CHECK (status IN ('draft', 'in_review', 'rejected', 'applied')),
  created_by    text        NOT NULL,                                   -- sub của người tạo
  submitted_by  text,                                                   -- sub của người gửi duyệt gần nhất
  reject_reason text        CHECK (char_length(reject_reason) <= 1000),
  prices        jsonb       NOT NULL DEFAULT '[]',                      -- [{VariantId, Price}]
  safety        jsonb,                                                  -- {Usage, Claims}; NULL = không đổi
  version       bigint      NOT NULL DEFAULT 0
);

-- Mỗi sản phẩm tối đa một bản sửa chưa áp dụng.
CREATE UNIQUE INDEX product_revision_open_idx ON product_revision (product_id) WHERE status <> 'applied';
