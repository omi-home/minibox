-- Phiên bản file bất biến (migration 0016_digital-file.sql): role app không sửa/xoá.
REVOKE UPDATE, DELETE, TRUNCATE ON file_version FROM catalog_app;
