-- Lịch sử trạng thái chỉ ghi thêm (migration 0013_product-status.sql): role app không sửa/xoá.
REVOKE UPDATE, DELETE, TRUNCATE ON product_status_history FROM catalog_app;
