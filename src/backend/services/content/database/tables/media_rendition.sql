-- Bảng media_rendition (migration 0004_media-image.sql): bản công khai đã mã hoá lại, tên theo hash nội dung.
CREATE TABLE media_rendition (
  media_id uuid    NOT NULL REFERENCES media_image (id),
  key      text    NOT NULL CHECK (key ~ '^public/[0-9a-f]{64}\.(avif|webp|jpg)$'),          -- bucket content-media, URL /media/<sha256>.<đuôi>
  width    integer NOT NULL CHECK (width > 0),
  height   integer NOT NULL CHECK (height > 0),
  format   text    NOT NULL CHECK (format IN ('avif', 'webp', 'jpeg')),
  size     bigint  NOT NULL CHECK (size > 0),
  PRIMARY KEY (media_id, key)
);
