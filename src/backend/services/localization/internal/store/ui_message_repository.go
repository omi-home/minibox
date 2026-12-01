package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"minibox/services/localization/internal/domain"
	"minibox/services/localization/internal/store/db"
)

// uniqueViolation là SQLSTATE khi chèn trùng khoá unique.
const uniqueViolation = "23505"

// UIMessageRepository cài app.UIMessageRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type UIMessageRepository struct{}

// FindForUpdate tải chuỗi bằng SELECT … FOR UPDATE; không có → domain.ErrMessageNotFound.
func (UIMessageRepository) FindForUpdate(ctx context.Context, namespace, key, localeCode string) (*domain.UIMessage, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetUIMessageForUpdate(ctx, db.GetUIMessageForUpdateParams{Namespace: namespace, Key: key, LocaleCode: localeCode})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrMessageNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải chuỗi: %w", err)
	}
	return restoreUIMessage(row), nil
}

// ListPendingForUpdate tải và khoá các chuỗi có published_text khác draft_text.
func (UIMessageRepository) ListPendingForUpdate(ctx context.Context, namespace, localeCode string) ([]*domain.UIMessage, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := queries.ListPendingUIMessagesForUpdate(ctx, db.ListPendingUIMessagesForUpdateParams{Namespace: namespace, LocaleCode: localeCode})
	if err != nil {
		return nil, fmt.Errorf("store: đọc chuỗi chờ xuất bản: %w", err)
	}
	messages := make([]*domain.UIMessage, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, restoreUIMessage(row))
	}
	return messages, nil
}

// Add chèn chuỗi mới; trùng (namespace, key, locale) → domain.ErrMessageVersionRequired (client tải lại rồi sửa với version).
func (UIMessageRepository) Add(ctx context.Context, message *domain.UIMessage) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	publishedText, publishedAt := published(message)
	err = queries.InsertUIMessage(ctx, db.InsertUIMessageParams{ID: message.ID(), Namespace: message.Namespace(), Key: message.Key(),
		LocaleCode: message.LocaleCode(), DraftText: message.DraftText(), PublishedText: publishedText, PublishedAt: publishedAt,
		UpdatedAt: message.UpdatedAt(), Version: message.Version()})
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == uniqueViolation {
		return domain.ErrMessageVersionRequired
	}
	if err != nil {
		return fmt.Errorf("store: thêm chuỗi: %w", err)
	}
	return nil
}

// Update lưu chuỗi khi version trong DB vẫn bằng message.Version() (tăng version); lệch → domain.ErrVersionConflict.
func (UIMessageRepository) Update(ctx context.Context, message *domain.UIMessage) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	publishedText, publishedAt := published(message)
	updated, err := queries.UpdateUIMessage(ctx, db.UpdateUIMessageParams{ID: message.ID(), DraftText: message.DraftText(),
		PublishedText: publishedText, PublishedAt: publishedAt, UpdatedAt: message.UpdatedAt(), Version: message.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật chuỗi: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}

// published trả bản công khai dạng cột (cả hai NULL khi chưa xuất bản, khớp CHECK của bảng).
func published(message *domain.UIMessage) (*string, *time.Time) {
	if message.PublishedAt().IsZero() {
		return nil, nil
	}
	text, at := message.PublishedText(), message.PublishedAt()
	return &text, &at
}

func restoreUIMessage(row db.UiMessage) *domain.UIMessage {
	var publishedAt time.Time
	if row.PublishedAt != nil {
		publishedAt = *row.PublishedAt
	}
	return domain.RestoreUIMessage(row.ID, row.Namespace, row.Key, row.LocaleCode, row.DraftText, valueOf(row.PublishedText),
		publishedAt, row.UpdatedAt, row.Version)
}
