-- Bảng file_version (migration 0016_digital-file.sql): phiên bản file bất biến, chỉ ghi thêm.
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
