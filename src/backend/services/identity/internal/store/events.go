package store

import (
	"context"

	"minibox/pkg/outbox"
)

// OutboxPublisher cài app.EventPublisher bằng outbox.Add: sự kiện ghi cùng transaction của uow.Do, relay gửi sau commit.
type OutboxPublisher struct{}

// Publish ghi event vào outbox; ngoài uow.Do trả outbox.ErrNoTransaction.
func (OutboxPublisher) Publish(ctx context.Context, messageType string, event any) error {
	return outbox.Add(ctx, messageType, event)
}
