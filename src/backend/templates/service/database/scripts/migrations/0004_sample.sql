-- Aggregate mẫu của template service (tools/newservice): đổi tên bảng/cột theo aggregate thật của service.
CREATE TABLE sample (
  id         uuid        PRIMARY KEY,                    -- UUIDv7 do ứng dụng sinh
  name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
  version    integer     NOT NULL DEFAULT 1,             -- optimistic concurrency
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
