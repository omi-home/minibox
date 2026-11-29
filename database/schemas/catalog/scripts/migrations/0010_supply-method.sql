-- Phương thức cung cấp của biến thể (BRD BR-CAT-03) và read model tồn khả dụng.
-- Biến thể có sẵn (chỉ dữ liệu dev trước bản phát hành) nhận stock_only; sau đó cột bắt buộc ứng dụng gửi giá trị (bỏ DEFAULT).
ALTER TABLE product_variant
  ADD COLUMN supply_method text NOT NULL DEFAULT 'stock_only'
  CHECK (supply_method IN ('stock_only', 'made_to_order', 'stock_then_make'));
ALTER TABLE product_variant ALTER COLUMN supply_method DROP DEFAULT;

-- Tồn khả dụng theo biến thể, chỉ để tách có sẵn/cần in và gắn nhãn. Thiếu dòng = 0 cho tới khi inventory (M2) phát sự kiện tồn.
CREATE TABLE available_stock (
  variant_id uuid        PRIMARY KEY REFERENCES product_variant (id),
  available  integer     NOT NULL CHECK (available >= 0),
  updated_at timestamptz NOT NULL
);
