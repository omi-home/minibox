-- Mẫu migration bảng outbox/inbox của pkg/outbox, pkg/inbox (spec §2.1, CR #595), thay bảng wolverine_* của bản .NET.
-- Chép từ templates/service/database/scripts/migrations/0003_outbox-inbox.sql khi port service sang Go, thêm tables/outbox.sql,
-- tables/inbox.sql (phần CREATE bên dưới) và xoá tables/wolverine.sql. Role app chỉ cần DML (quyền mặc định từ bootstrap).
--
-- Xả message tồn trước khi chuyển: dừng nhận request ở service .NET, chờ Wolverine gửi hết outbox và xử lý hết inbox, rồi mới
-- deploy bản Go. Migration tự chặn (lỗi, không xoá gì) nếu còn envelope chưa gửi/chưa xử lý hoặc dead letter chưa xử lý.
-- ponytail: chưa dọn dòng cũ; khi bảng lớn thêm job: DELETE FROM outbox WHERE sent_at < now() - interval '7 days'
-- (inbox giữ lâu hơn cửa sổ redeliver của broker, vd. 30 ngày).

DO $$
BEGIN
  -- Lồng IF: PL/pgSQL lập kế hoạch cả biểu thức nên không gộp to_regclass và truy vấn bảng bằng AND.
  IF to_regclass('wolverine_outgoing_envelopes') IS NOT NULL THEN
    IF EXISTS (SELECT 1 FROM wolverine_outgoing_envelopes) THEN
      RAISE EXCEPTION 'wolverine_outgoing_envelopes còn message chưa gửi: chạy service .NET tới khi outbox rỗng rồi migrate lại';
    END IF;
    IF EXISTS (SELECT 1 FROM wolverine_incoming_envelopes WHERE status <> 'Handled') THEN
      RAISE EXCEPTION 'wolverine_incoming_envelopes còn message chưa xử lý: chạy service .NET tới khi inbox xử lý hết rồi migrate lại';
    END IF;
    IF EXISTS (SELECT 1 FROM wolverine_dead_letters) THEN
      RAISE EXCEPTION 'wolverine_dead_letters còn message: replay hoặc lưu lại rồi xoá trước khi migrate';
    END IF;
  END IF;
END
$$;

DROP TABLE IF EXISTS wolverine_outgoing_envelopes, wolverine_incoming_envelopes, wolverine_dead_letters,
  wolverine_dead_letter_history, wolverine_node_assignments, wolverine_control_queue, wolverine_nodes,
  wolverine_node_records, wolverine_agent_restrictions;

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
