-- Cấu phần chi phí ước tính theo biến thể (BRD §4.4): dữ liệu nội bộ, bảng riêng, độc lập với giá bán (product_variant.price).
CREATE TABLE product_variant_cost (
  variant_id      uuid   PRIMARY KEY REFERENCES product_variant (id),
  material        bigint NOT NULL CHECK (material BETWEEN 0 AND 1000000000000),
  machine         bigint NOT NULL CHECK (machine BETWEEN 0 AND 1000000000000),
  labor           bigint NOT NULL CHECK (labor BETWEEN 0 AND 1000000000000),
  parts           bigint NOT NULL CHECK (parts BETWEEN 0 AND 1000000000000),
  post_processing bigint NOT NULL CHECK (post_processing BETWEEN 0 AND 1000000000000),
  waste           bigint NOT NULL CHECK (waste BETWEEN 0 AND 1000000000000),
  packaging       bigint NOT NULL CHECK (packaging BETWEEN 0 AND 1000000000000)
);
