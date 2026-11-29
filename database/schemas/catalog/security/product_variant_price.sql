-- Lịch sử giá chỉ ghi thêm (migration 0011_variant-price.sql): role app không sửa/xoá.
REVOKE UPDATE, DELETE, TRUNCATE ON product_variant_price FROM catalog_app;
