-- Thông tin sử dụng và cảnh báo an toàn theo nhóm, tuyên bố an toàn có tệp căn cứ (BRD §4.3).
ALTER TABLE product_type ADD COLUMN requires_safety_info boolean NOT NULL DEFAULT false;

CREATE TABLE product_type_warning (
  product_type_id uuid NOT NULL REFERENCES product_type (id),
  locale          text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
  text            text NOT NULL CHECK (length(text) BETWEEN 1 AND 2000),
  PRIMARY KEY (product_type_id, locale)
);

CREATE TABLE product_usage (
  product_id uuid NOT NULL REFERENCES product (id),
  locale     text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
  text       text NOT NULL CHECK (length(text) BETWEEN 1 AND 10000),
  PRIMARY KEY (product_id, locale)
);

-- Tệp căn cứ là upload mục đích 'evidence' (bucket catalog-evidence); ứng dụng kiểm đã đạt kiểm trước khi lưu.
ALTER TABLE file_upload ADD COLUMN purpose text NOT NULL DEFAULT 'print_file' CHECK (purpose IN ('print_file', 'evidence'));
ALTER TABLE file_upload DROP CONSTRAINT file_upload_kind_check;
ALTER TABLE file_upload ADD CONSTRAINT file_upload_kind_check
  CHECK ((purpose = 'print_file' AND kind IN ('stl', '3mf', 'step')) OR (purpose = 'evidence' AND kind IN ('png', 'jpeg', 'pdf')));

CREATE TABLE product_safety_claim (
  id                 uuid    PRIMARY KEY,                             -- UUIDv7 do ứng dụng sinh
  product_id         uuid    NOT NULL REFERENCES product (id),
  sort_order         integer NOT NULL,
  kind               text    NOT NULL CHECK (kind IN ('aquatic_safety', 'material')),
  evidence_upload_id uuid    NOT NULL REFERENCES file_upload (id)    -- tuyên bố không lưu được nếu thiếu tệp căn cứ
);

CREATE INDEX product_safety_claim_product_idx ON product_safety_claim (product_id);

CREATE TABLE product_safety_claim_translation (
  claim_id  uuid NOT NULL REFERENCES product_safety_claim (id) ON DELETE CASCADE,
  locale    text NOT NULL CHECK (locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$'),
  statement text NOT NULL CHECK (length(statement) BETWEEN 1 AND 1000),
  PRIMARY KEY (claim_id, locale)
);
