-- Bảng file_upload (migration 0014_file-upload.sql, 0015_product-safety.sql): upload file in qua presigned PUT vào quarantine/, chỉ dùng được khi status = 'ready'.
CREATE TABLE file_upload (
  id            uuid        PRIMARY KEY,                               -- UUIDv7 do ứng dụng sinh; key S3 suy từ id
  file_name     text        NOT NULL CHECK (char_length(file_name) BETWEEN 1 AND 255),
  content_type  text        NOT NULL,
  kind          text        NOT NULL,
  declared_size bigint      NOT NULL CHECK (declared_size BETWEEN 1 AND 104857600),
  status        text        NOT NULL CHECK (status IN ('pending', 'scanning', 'ready', 'rejected')),
  reject_reason text        CHECK (reject_reason IN ('missing', 'size_mismatch', 'format_mismatch', 'infected')),
  sha256        text        CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  created_by    text        NOT NULL,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  version       bigint      NOT NULL DEFAULT 0,
  CHECK ((status = 'ready') = (sha256 IS NOT NULL)),
  CHECK ((status = 'rejected') = (reject_reason IS NOT NULL)),
  purpose       text        NOT NULL DEFAULT 'print_file' CHECK (purpose IN ('print_file', 'evidence')),
  CONSTRAINT file_upload_kind_check
    CHECK ((purpose = 'print_file' AND kind IN ('stl', '3mf', 'step')) OR (purpose = 'evidence' AND kind IN ('png', 'jpeg', 'pdf')))
);
