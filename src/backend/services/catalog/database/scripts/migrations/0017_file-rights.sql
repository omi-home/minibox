-- Hồ sơ nguồn, ba quyền tách riêng và giấy phép bán kèm file (BRD §4.2). Một dòng mỗi file, thay toàn bộ khi sửa.
CREATE TABLE file_source (
  file_id                    uuid    PRIMARY KEY REFERENCES digital_file (id),
  kind                       text    NOT NULL CHECK (kind IN ('own', 'commissioned', 'licensed', 'free')),
  owner                      text    CHECK (length(owner) <= 1000),                   -- chủ sở hữu/tác giả
  source_url                 text    CHECK (length(source_url) <= 1000),
  license                    text    CHECK (length(license) <= 1000),                 -- giấy phép nguồn
  evidence_upload_id         uuid    REFERENCES file_upload (id),                      -- bằng chứng tại thời điểm nhận (upload evidence)
  valid_until                date,                                                     -- NULL = vô thời hạn
  scope                      text    CHECK (length(scope) <= 1000),
  attribution                text    CHECK (length(attribution) <= 1000),             -- ghi công nguồn yêu cầu
  print_for_sale             boolean NOT NULL,                                         -- quyền in sản phẩm để bán
  distribute_file            boolean NOT NULL,                                         -- quyền phân phối file
  grant_buyer_print_for_sale boolean NOT NULL,                                         -- quyền cấp cho người mua in ra bán
  share_alike                boolean NOT NULL,
  CHECK (kind = 'own' OR (owner IS NOT NULL AND license IS NOT NULL))
);

CREATE TABLE file_sale_license (
  file_id               uuid    PRIMARY KEY REFERENCES digital_file (id),
  kind                  text    NOT NULL CHECK (kind IN ('personal', 'commercial')),
  forbid_redistribution boolean NOT NULL,                                              -- điều khoản mặc định cấm bán/chia sẻ file gốc
  include_attribution   boolean NOT NULL
);
