-- File số (BRD §4.2): đối tượng độc lập liên kết sản phẩm/biến thể; mỗi phiên bản bất biến, có SHA-256, phiên bản mới không ghi đè bản cũ.
CREATE TABLE digital_file (
  id         uuid        PRIMARY KEY,                                -- UUIDv7 do ứng dụng sinh
  product_id uuid        NOT NULL REFERENCES product (id),
  variant_id uuid        REFERENCES product_variant (id),             -- NULL = dùng cho cả sản phẩm
  name       text        NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  created_at timestamptz NOT NULL,
  version    bigint      NOT NULL DEFAULT 0
);

CREATE INDEX digital_file_product_idx ON digital_file (product_id);

CREATE TABLE file_version (
  id         uuid        PRIMARY KEY,                                -- UUIDv7 do ứng dụng sinh
  file_id    uuid        NOT NULL REFERENCES digital_file (id),
  number     integer     NOT NULL CHECK (number >= 1),
  upload_id  uuid        NOT NULL UNIQUE REFERENCES file_upload (id), -- nội dung = files/{upload_id} ở catalog-files, mỗi upload một phiên bản
  sha256     text        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  size       bigint      NOT NULL CHECK (size > 0),
  kind       text        NOT NULL CHECK (kind IN ('stl', '3mf', 'step')),
  file_name  text        NOT NULL CHECK (length(file_name) BETWEEN 1 AND 255),
  created_by text        NOT NULL,
  created_at timestamptz NOT NULL,
  UNIQUE (file_id, number)
);

-- Phiên bản file bất biến: role app không sửa/xoá.
REVOKE UPDATE, DELETE, TRUNCATE ON file_version FROM catalog_app;
