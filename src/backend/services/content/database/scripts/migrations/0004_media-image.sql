-- Ảnh công khai (spec §7.1): tải vào quarantine/, kiểm + mã hoá lại bằng libvips; các bản công khai không metadata, tên theo hash nội dung.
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

CREATE TABLE media_rendition (
  media_id uuid    NOT NULL REFERENCES media_image (id),
  key      text    NOT NULL CHECK (key ~ '^public/[0-9a-f]{64}\.(avif|webp|jpg)$'),          -- bucket content-media, URL /media/<sha256>.<đuôi>
  width    integer NOT NULL CHECK (width > 0),
  height   integer NOT NULL CHECK (height > 0),
  format   text    NOT NULL CHECK (format IN ('avif', 'webp', 'jpeg')),
  size     bigint  NOT NULL CHECK (size > 0),
  PRIMARY KEY (media_id, key)
);
