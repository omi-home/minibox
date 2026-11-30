-- Danh tính Google/Facebook đã liên kết (#515, spec §3.3): một danh tính (provider, subject) chỉ thuộc một tài khoản.
-- subject = id ổn định phía provider (sub của Google, id của Facebook); không lưu token của provider.
CREATE TABLE external_login (
  provider    text        NOT NULL CHECK (provider IN ('google', 'facebook')),
  subject     text        NOT NULL CHECK (length(subject) BETWEEN 1 AND 255),
  account_id  uuid        NOT NULL REFERENCES account (id),
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (provider, subject)
);
CREATE INDEX external_login_account_idx ON external_login (account_id);
