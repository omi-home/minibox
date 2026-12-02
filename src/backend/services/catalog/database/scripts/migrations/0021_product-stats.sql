-- Bảng product_stats (migration 0021_product-stats.sql): read model cho sắp xếp bán chạy/đánh giá (spec §7.2). Thiếu dòng = 0; consumer sự kiện order/review ghi sau (M2).
CREATE TABLE product_stats (
  product_id uuid          PRIMARY KEY REFERENCES product (id),
  sold_count integer       NOT NULL DEFAULT 0 CHECK (sold_count >= 0),
  rating     numeric(3, 2) NOT NULL DEFAULT 0 CHECK (rating BETWEEN 0 AND 5)
);
