-- Hồ sơ và sổ địa chỉ của khách (#517, FR #249). Họ tên và số điện thoại liên hệ nằm trên account (NULL = chưa nhập); số điện thoại
-- lưu dạng chuẩn hoá (chỉ chữ số, có thể có + đầu) và không dùng để đăng nhập (spec §3.1, OPEN-07).
ALTER TABLE account
  ADD COLUMN full_name text CHECK (length(full_name) BETWEEN 1 AND 100),
  ADD COLUMN phone     text CHECK (phone ~ '^\+?[0-9]{8,15}$');

-- Địa chỉ nhận hàng theo đơn vị hành chính hai cấp (tỉnh/thành, phường/xã). Mỗi tài khoản tối đa 20 địa chỉ (ứng dụng kiểm khi
-- đã khoá dòng account), tối đa một địa chỉ mặc định (index unique một phần).
CREATE TABLE address (
  id             uuid        PRIMARY KEY,           -- UUIDv7 do ứng dụng sinh
  account_id     uuid        NOT NULL REFERENCES account (id),
  recipient_name text        NOT NULL CHECK (length(recipient_name) BETWEEN 1 AND 100),
  phone          text        NOT NULL CHECK (phone ~ '^\+?[0-9]{8,15}$'),
  line           text        NOT NULL CHECK (length(line) BETWEEN 1 AND 200),
  ward           text        NOT NULL CHECK (length(ward) BETWEEN 1 AND 100),
  province       text        NOT NULL CHECK (length(province) BETWEEN 1 AND 100),
  is_default     boolean     NOT NULL DEFAULT false,
  created_at     timestamptz NOT NULL DEFAULT now(),
  version        bigint      NOT NULL DEFAULT 0
);
CREATE INDEX address_account_idx ON address (account_id);
CREATE UNIQUE INDEX address_one_default_idx ON address (account_id) WHERE is_default;
