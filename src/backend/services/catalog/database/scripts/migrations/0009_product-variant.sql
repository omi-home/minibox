-- Biến thể sản phẩm (BRD BR-CAT-02/04): mỗi tổ hợp được chọn của thuộc tính tạo biến thể là một dòng, SKU duy nhất toàn hệ thống,
-- chế độ theo dõi sku/lot/serial, khối lượng/kích thước, ảnh (khoá object trong bucket catalog-files); vô hiệu bằng active = false.
-- Tổ hợp chỉ duy nhất trong sản phẩm (kiểm ở aggregate, dưới version của product).

CREATE TABLE product_variant (
  id            uuid      PRIMARY KEY,                              -- UUIDv7 do ứng dụng sinh
  product_id    uuid      NOT NULL REFERENCES product (id),
  sku           text      NOT NULL CHECK (sku ~ '^[A-Z0-9][A-Z0-9._-]{0,63}$'),
  tracking_mode text      NOT NULL CHECK (tracking_mode IN ('sku', 'lot', 'serial')),
  active        boolean   NOT NULL DEFAULT true,
  weight_grams  integer   CHECK (weight_grams > 0),
  length_mm     integer   CHECK (length_mm > 0),
  width_mm      integer   CHECK (width_mm > 0),
  height_mm     integer   CHECK (height_mm > 0),
  images        text[]    NOT NULL DEFAULT '{}' CHECK (cardinality(images) <= 20)
);

CREATE UNIQUE INDEX product_variant_sku ON product_variant (sku);
CREATE INDEX product_variant_product_idx ON product_variant (product_id);

-- Một dòng mỗi thuộc tính tạo biến thể của nhóm; value là mã giá trị cho phép.
-- FK attribute không cascade: sửa nhóm không được bỏ thuộc tính đang dùng (kiểm ở ứng dụng).
CREATE TABLE product_variant_option (
  variant_id   uuid NOT NULL REFERENCES product_variant (id),
  attribute_id uuid NOT NULL REFERENCES attribute (id),
  value        text NOT NULL CHECK (length(value) BETWEEN 1 AND 50),
  PRIMARY KEY (variant_id, attribute_id)
);

CREATE INDEX product_variant_option_attribute_idx ON product_variant_option (attribute_id);
