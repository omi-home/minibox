-- Media sản phẩm/biến thể (BRD §4.2, spec §7.1): tham chiếu ảnh công khai của service content (id MediaImage, không FK xuyên service),
-- thứ tự, alt theo locale; asset xem trước 3D ở bucket catalog-preview, tách khỏi file in.
CREATE TABLE product_gallery (
  product_id uuid   PRIMARY KEY REFERENCES product (id),
  version    bigint NOT NULL DEFAULT 0
);

CREATE TABLE product_media (
  id         uuid    PRIMARY KEY,                                    -- UUIDv7 do ứng dụng sinh
  product_id uuid    NOT NULL REFERENCES product_gallery (product_id),
  variant_id uuid    REFERENCES product_variant (id),                 -- NULL = ảnh chung của sản phẩm
  media_id   uuid    NOT NULL,                                        -- id MediaImage ở service content
  position   integer NOT NULL CHECK (position >= 0)
);

CREATE INDEX product_media_product_idx ON product_media (product_id, position);

CREATE TABLE product_media_alt (
  media_row_id uuid NOT NULL REFERENCES product_media (id) ON DELETE CASCADE,
  locale       text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
  text         text NOT NULL CHECK (length(text) BETWEEN 1 AND 300),
  PRIMARY KEY (media_row_id, locale)
);

-- Asset xem trước: object preview/{sha256}.glb ở catalog-preview (đã tối ưu, sinh từ file in nhưng là object khác). Key chỉ có dạng này nên
-- không thể trỏ tới files/{upload_id} (file in) hay quarantine/.
CREATE TABLE product_preview (
  id         uuid    PRIMARY KEY,                                    -- UUIDv7 do ứng dụng sinh
  product_id uuid    NOT NULL REFERENCES product_gallery (product_id),
  variant_id uuid    REFERENCES product_variant (id),
  sha256     text    NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  position   integer NOT NULL CHECK (position >= 0)
);

CREATE INDEX product_preview_product_idx ON product_preview (product_id, position);
