package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minibox/pkg/uow"
	"minibox/services/localization/internal/domain"
	"minibox/services/localization/internal/store/db"
)

// ErrNoTransaction là lỗi khi repository được gọi ngoài uow.Do.
var ErrNoTransaction = errors.New("store: phải chạy trong uow.Do")

// queriesInTransaction trả query sqlc chạy trên transaction mà uow.Do đang mở ở ctx.
func queriesInTransaction(ctx context.Context) (*db.Queries, error) {
	tx, ok := uow.Tx(ctx)
	if !ok {
		return nil, ErrNoTransaction
	}
	return db.New(tx), nil
}

// nullable đổi chuỗi rỗng (quy ước "không có" của domain) thành NULL của cột.
func nullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// valueOf đổi NULL thành chuỗi rỗng.
func valueOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// LocaleRepository cài app.LocaleRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type LocaleRepository struct{}

// LockFallbacks lấy pg_advisory_xact_lock của bảng locale rồi đọc fallback của mọi locale.
func (LocaleRepository) LockFallbacks(ctx context.Context) (map[string]string, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	if err := queries.LockLocales(ctx); err != nil {
		return nil, fmt.Errorf("store: khoá locale: %w", err)
	}
	rows, err := queries.ListLocaleFallbacks(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: đọc fallback: %w", err)
	}
	fallbacks := make(map[string]string, len(rows))
	for _, row := range rows {
		fallbacks[row.Code] = valueOf(row.FallbackCode)
	}
	return fallbacks, nil
}

// GetForUpdate tải locale bằng SELECT … FOR UPDATE; không có → domain.ErrLocaleNotFound.
func (LocaleRepository) GetForUpdate(ctx context.Context, code string) (*domain.Locale, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetLocaleForUpdate(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrLocaleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải locale: %w", err)
	}
	return domain.RestoreLocale(row.Code, row.Name, row.Enabled, row.SortOrder, valueOf(row.FallbackCode), row.Version), nil
}

// Exists báo có locale code.
func (LocaleRepository) Exists(ctx context.Context, code string) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	exists, err := queries.LocaleExists(ctx, code)
	if err != nil {
		return false, fmt.Errorf("store: kiểm locale: %w", err)
	}
	return exists, nil
}

// Add chèn locale mới.
func (LocaleRepository) Add(ctx context.Context, locale *domain.Locale) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertLocale(ctx, db.InsertLocaleParams{Code: locale.Code(), Name: locale.Name(), Enabled: locale.Enabled(),
		SortOrder: locale.SortOrder(), FallbackCode: nullable(locale.FallbackCode()), Version: locale.Version()}); err != nil {
		return fmt.Errorf("store: thêm locale: %w", err)
	}
	return nil
}

// Update lưu locale khi version trong DB vẫn bằng locale.Version() (tăng version); lệch → domain.ErrVersionConflict.
func (LocaleRepository) Update(ctx context.Context, locale *domain.Locale) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateLocale(ctx, db.UpdateLocaleParams{Code: locale.Code(), Name: locale.Name(), Enabled: locale.Enabled(),
		SortOrder: locale.SortOrder(), FallbackCode: nullable(locale.FallbackCode()), Version: locale.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật locale: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}
