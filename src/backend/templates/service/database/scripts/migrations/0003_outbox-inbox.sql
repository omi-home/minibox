-- Mẫu migration bảng outbox/inbox của pkg/outbox, pkg/inbox (spec §2.1, CR #595). tools/newservice sinh sẵn vào
-- services/<svc>/database/ (cùng tables/outbox.sql, tables/inbox.sql); pkg/outbox, pkg/inbox test trên chính file này.
-- Role app chỉ cần DML (quyền mặc định từ bootstrap).
-- ponytail: chưa dọn dòng cũ; khi bảng lớn thêm job: DELETE FROM outbox WHERE sent_at < now() - interval '7 days'
-- (inbox giữ lâu hơn cửa sổ redeliver của broker, vd. 30 ngày).

-- Outbox: ghi cùng transaction với dữ liệu nghiệp vụ (outbox.Add trong uow.Do); relay gửi rồi đánh dấu sent_at.
CREATE TABLE outbox (
  id              uuid        PRIMARY KEY,               -- message_id (UUIDv7, tăng theo thời gian = thứ tự gửi)
  type            text        NOT NULL,                  -- tên sự kiện có phiên bản = exchange fanout, vd. catalog.VariantChanged.v1
  payload         jsonb       NOT NULL,
  headers         jsonb       NOT NULL DEFAULT '{}',     -- traceparent/baggage của request ghi
  occurred_at     timestamptz NOT NULL DEFAULT now(),
  attempts        integer     NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),    -- backoff khi broker lỗi
  last_error      text,
  sent_at         timestamptz                            -- NULL = chưa gửi; cảnh báo khi tồn > 5 phút (spec §8)
);
CREATE INDEX outbox_pending ON outbox (next_attempt_at) WHERE sent_at IS NULL;

-- Inbox: khử trùng phía nhận theo (queue, message id), ghi cùng transaction với handler. Khoá kèm queue để hai queue của
-- cùng service bind một exchange fanout đều nhận được sự kiện.
CREATE TABLE inbox (
  queue       text        NOT NULL,
  message_id  text        NOT NULL,
  type        text        NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (queue, message_id)
);
