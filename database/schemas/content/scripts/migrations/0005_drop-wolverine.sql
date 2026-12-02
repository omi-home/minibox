-- Gỡ bảng wolverine_* của bản .NET (CR #595, #625). Bản Go của content không phát/nhận sự kiện: worker nền lấy việc thẳng từ
-- media_image (status processing), nên không cần outbox/inbox.
--
-- Xả message tồn trước khi chuyển: dừng nhận request ở service .NET, chờ Wolverine xử lý hết lệnh nội bộ InspectUpload rồi mới
-- deploy bản Go. Migration tự chặn (lỗi, không xoá gì) nếu còn envelope chưa gửi/chưa xử lý hoặc dead letter chưa xử lý.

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
