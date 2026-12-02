-- Mẫu migration bảng audit của service — pkg/audit (audit.Write trong uow.Do) ghi một dòng cho mỗi domain event,
-- cùng transaction với dữ liệu và outbox. tools/newservice sinh sẵn vào services/<svc>/database/ (cùng tables/audit_log.sql + security/audit_log.sql).
-- Chỉ ghi thêm như templates/service/database/patterns/append-only-table.sql: thu UPDATE/DELETE/TRUNCATE khỏi role app.

CREATE TABLE audit_log (
  id             uuid        PRIMARY KEY,           -- UUIDv7 do ứng dụng sinh
  occurred_at    timestamptz NOT NULL,
  actor          text        NOT NULL,              -- sub của người gọi, hoặc 'system'
  action         text        NOT NULL,              -- tên domain event
  aggregate_type text        NOT NULL,
  aggregate_id   text        NOT NULL,
  payload        jsonb       NOT NULL
);

CREATE INDEX audit_log_aggregate ON audit_log (aggregate_type, aggregate_id, occurred_at);

REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM sample_app;
