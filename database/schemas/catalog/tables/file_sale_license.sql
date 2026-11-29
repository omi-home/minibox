-- Bảng file_sale_license (migration 0017_file-rights.sql): giấy phép bán kèm file.
CREATE TABLE file_sale_license (
  file_id               uuid    PRIMARY KEY REFERENCES digital_file (id),
  kind                  text    NOT NULL CHECK (kind IN ('personal', 'commercial')),
  forbid_redistribution boolean NOT NULL,                                              -- điều khoản mặc định cấm bán/chia sẻ file gốc
  include_attribution   boolean NOT NULL
);
