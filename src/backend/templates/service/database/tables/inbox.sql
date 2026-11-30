-- Inbox (pkg/inbox, spec §2.1): khử trùng phía nhận theo (queue, message id).
CREATE TABLE inbox (
  queue       text        NOT NULL,
  message_id  text        NOT NULL,
  type        text        NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (queue, message_id)
);
