// Package outbox là transactional outbox tự viết (spec §2.1, CR #595): Add ghi message vào bảng outbox của schema service
// trong transaction của uow.Do; Relay đọc theo lô bằng FOR UPDATE SKIP LOCKED, gửi qua Publisher (RabbitMQ có publisher
// confirm) và chỉ đánh dấu đã gửi sau khi broker xác nhận (at-least-once).
//
// Bảng tạo bằng migration từ templates/service/database/scripts/migrations/0003_outbox-inbox.sql. Tầng app không import gói này: app định nghĩa port
// phát sự kiện, adapter ở store gọi Add.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/propagation"

	"minibox/pkg/uow"
)

// Message là một message đã ghi vào outbox, giao cho Publisher.
type Message struct {
	// ID là message_id (UUIDv7), phía nhận khử trùng theo giá trị này.
	ID string
	// Type là tên sự kiện có phiên bản, đồng thời là exchange fanout, vd. "catalog.VariantChanged.v1".
	Type string
	// Payload là JSON của sự kiện (struct trong contracts của service).
	Payload []byte
	// Headers mang traceparent/baggage của request đã ghi message.
	Headers map[string]string
}

// ErrNoTransaction là lỗi khi Add được gọi ngoài uow.Do.
var ErrNoTransaction = errors.New("outbox: phải ghi trong uow.Do")

// Add ghi event (marshal JSON) với tên messageType vào outbox trong transaction của uow.Do đang mở ở ctx, kèm traceparent
// của ctx (không mang baggage để dữ liệu ngữ cảnh không đi ra service khác). Message chỉ được gửi nếu transaction commit. Ngoài uow.Do trả ErrNoTransaction.
func Add(ctx context.Context, messageType string, event any) error {
	tx, ok := uow.Tx(ctx)
	if !ok {
		return ErrNoTransaction
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("outbox: payload %s: %w", messageType, err)
	}
	headers := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, headers)
	headersJSON, err := json.Marshal(headers)
	if err != nil {
		return fmt.Errorf("outbox: headers: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("outbox: sinh id: %w", err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO outbox (id, type, payload, headers) VALUES ($1, $2, $3, $4)",
		id, messageType, payload, headersJSON); err != nil {
		return fmt.Errorf("outbox: ghi %s: %w", messageType, err)
	}
	return nil
}

// Publisher gửi một message và chỉ trả nil khi broker đã xác nhận.
type Publisher interface {
	Publish(ctx context.Context, message Message) error
}

// Relay chuyển message chưa gửi trong outbox sang Publisher. Chạy nhiều bản song song an toàn (SKIP LOCKED).
type Relay struct {
	database  uow.TransactionStarter
	publisher Publisher
	// BatchSize là số message tối đa mỗi lượt; Interval là thời gian chờ khi outbox đã hết message tới hạn.
	BatchSize int
	Interval  time.Duration
}

// NewRelay tạo Relay đọc outbox qua database (pool role <svc>_app) và gửi bằng publisher; lô 100, chờ 1 giây.
func NewRelay(database uow.TransactionStarter, publisher Publisher) *Relay {
	return &Relay{database: database, publisher: publisher, BatchSize: 100, Interval: time.Second}
}

// maxBackoff là trần thời gian chờ giữa hai lần gửi lại một message khi broker lỗi.
const maxBackoff = 5 * time.Minute

// PublishTimeout giới hạn thời gian chờ broker xác nhận một message: relay đang giữ khoá dòng outbox trong lúc gửi.
const PublishTimeout = 10 * time.Second

// Run lặp RelayOnce tới khi ctx bị huỷ; lỗi được log và thử lại ở lượt sau. Gọi trong goroutine từ cmd/<svc>.
func (relay *Relay) Run(ctx context.Context) {
	for {
		sent, err := relay.RelayOnce(ctx)
		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "outbox: relay lỗi", "error", err)
		}
		if sent == relay.BatchSize && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(relay.Interval):
		}
	}
}

// RelayOnce gửi một lô message tới hạn theo thứ tự id và trả số message đã gửi. Message gửi lỗi được ghi lỗi, tăng attempts,
// hẹn gửi lại sau backoff mũ (tối đa maxBackoff); lô dừng ở message lỗi đầu tiên để giữ thứ tự.
func (relay *Relay) RelayOnce(ctx context.Context) (sent int, err error) {
	var publishFailure error // trả sau commit để lần thử lỗi đã ghi không bị rollback
	err = pgx.BeginFunc(ctx, relay.database, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text, type, payload, headers FROM outbox
			WHERE sent_at IS NULL AND next_attempt_at <= now() ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, relay.BatchSize)
		if err != nil {
			return fmt.Errorf("outbox: đọc lô: %w", err)
		}
		messages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Message, error) {
			var message Message
			err := row.Scan(&message.ID, &message.Type, &message.Payload, &message.Headers)
			return message, err
		})
		if err != nil {
			return fmt.Errorf("outbox: đọc lô: %w", err)
		}
		for _, message := range messages {
			publishContext, cancel := context.WithTimeout(ctx, PublishTimeout)
			publishErr := relay.publisher.Publish(publishContext, message)
			cancel()
			if publishErr != nil {
				if _, err := tx.Exec(ctx, `UPDATE outbox SET attempts = attempts + 1, last_error = $2,
					next_attempt_at = now() + least(interval '1 second' * power(2, least(attempts, 20)), $3::interval) WHERE id = $1`,
					message.ID, publishErr.Error(), maxBackoff); err != nil {
					return fmt.Errorf("outbox: ghi lỗi gửi: %w", err)
				}
				publishFailure = fmt.Errorf("outbox: gửi %s %s: %w", message.Type, message.ID, publishErr)
				return nil
			}
			if _, err := tx.Exec(ctx, "UPDATE outbox SET sent_at = now(), last_error = NULL WHERE id = $1", message.ID); err != nil {
				return fmt.Errorf("outbox: đánh dấu đã gửi: %w", err)
			}
			sent++
		}
		return nil
	})
	if err != nil {
		return sent, err
	}
	return sent, publishFailure
}
