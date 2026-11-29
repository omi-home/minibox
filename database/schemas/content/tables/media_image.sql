-- Bảng media_image (migration 0004_media-image.sql): ảnh công khai tải lên và trạng thái xử lý.
CREATE TABLE media_image (
  id            uuid        PRIMARY KEY,                                                      -- UUIDv7 do ứng dụng sinh
  file_name     text        NOT NULL CHECK (length(file_name) BETWEEN 1 AND 255),
  kind          text        NOT NULL CHECK (kind IN ('png', 'jpeg', 'webp')),
  declared_size bigint      NOT NULL CHECK (declared_size BETWEEN 1 AND 20971520),
  status        text        NOT NULL CHECK (status IN ('pending', 'processing', 'ready', 'rejected')),
  reject_reason text,
  sha256        text        CHECK (sha256 ~ '^[0-9a-f]{64}$'),                                -- của ảnh gốc
  width         integer     CHECK (width > 0),
  height        integer     CHECK (height > 0),
  created_by    text        NOT NULL,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  version       bigint      NOT NULL DEFAULT 0
);
