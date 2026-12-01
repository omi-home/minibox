package store

import (
	"context"
	"fmt"

	"minibox/services/localization/internal/app/query"
	"minibox/services/localization/internal/store/db"
)

// baseCurrency là tiền gốc của giao dịch: luôn quy đổi 1 đồng, không có dòng exchange_rate (CHECK của bảng).
const baseCurrency = "VND"

// Reader cài query.LocaleReader và query.MessageReader bằng read query sqlc chiếu thẳng DTO, chạy trên pool ngoài transaction.
type Reader struct {
	queries *db.Queries
}

// NewReader tạo Reader trên database (pool role localization_app; *pgxpool.Pool thoả db.DBTX).
func NewReader(database db.DBTX) *Reader {
	return &Reader{queries: db.New(database)}
}

// ListEnabledLocales cài query.LocaleReader.
func (reader *Reader) ListEnabledLocales(ctx context.Context) ([]query.LocaleDTO, error) {
	rows, err := reader.queries.ListEnabledLocales(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: đọc locale: %w", err)
	}
	locales := make([]query.LocaleDTO, 0, len(rows))
	for _, row := range rows {
		locales = append(locales, query.LocaleDTO{Code: row.Code, Name: row.Name, FallbackCode: valueOf(row.FallbackCode)})
	}
	return locales, nil
}

// ListAllLocales cài query.LocaleReader.
func (reader *Reader) ListAllLocales(ctx context.Context) ([]query.LocaleAdminDTO, error) {
	rows, err := reader.queries.ListAllLocales(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: đọc locale: %w", err)
	}
	locales := make([]query.LocaleAdminDTO, 0, len(rows))
	for _, row := range rows {
		locales = append(locales, query.LocaleAdminDTO{Code: row.Code, Name: row.Name, Enabled: row.Enabled, SortOrder: row.SortOrder,
			FallbackCode: valueOf(row.FallbackCode), Version: row.Version})
	}
	return locales, nil
}

// ListEnabledCurrencies cài query.LocaleReader; VND luôn quy đổi 1.
func (reader *Reader) ListEnabledCurrencies(ctx context.Context) ([]query.CurrencyDTO, error) {
	rows, err := reader.queries.ListEnabledCurrencies(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: đọc tiền tệ: %w", err)
	}
	currencies := make([]query.CurrencyDTO, 0, len(rows))
	for _, row := range rows {
		currency := query.CurrencyDTO{Code: row.Code, Name: row.Name, Symbol: row.Symbol, MinorUnit: row.MinorUnit,
			VndPerUnit: row.VndPerUnit, RateEffectiveAt: row.RateEffectiveAt}
		if row.Code == baseCurrency {
			one := 1.0
			currency.VndPerUnit = &one
		}
		currencies = append(currencies, currency)
	}
	return currencies, nil
}

// LocaleFallbacks cài query.MessageReader.
func (reader *Reader) LocaleFallbacks(ctx context.Context) (map[string]string, map[string]bool, error) {
	rows, err := reader.queries.ListLocaleFallbacks(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("store: đọc fallback: %w", err)
	}
	fallbacks, enabled := make(map[string]string, len(rows)), make(map[string]bool, len(rows))
	for _, row := range rows {
		fallbacks[row.Code], enabled[row.Code] = valueOf(row.FallbackCode), row.Enabled
	}
	return fallbacks, enabled, nil
}

// ListPublishedMessages cài query.MessageReader.
func (reader *Reader) ListPublishedMessages(ctx context.Context, namespace string, localeCodes []string) ([]query.PublishedMessageRow, error) {
	rows, err := reader.queries.ListPublishedUIMessages(ctx, db.ListPublishedUIMessagesParams{Namespace: namespace, LocaleCodes: localeCodes})
	if err != nil {
		return nil, fmt.Errorf("store: đọc chuỗi đã xuất bản: %w", err)
	}
	messages := make([]query.PublishedMessageRow, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, query.PublishedMessageRow{LocaleCode: row.LocaleCode, Key: row.Key, Text: row.PublishedText})
	}
	return messages, nil
}

// ListMessages cài query.MessageReader.
func (reader *Reader) ListMessages(ctx context.Context, namespace, localeCode string) ([]query.UIMessageDTO, error) {
	rows, err := reader.queries.ListUIMessages(ctx, db.ListUIMessagesParams{Namespace: namespace, LocaleCode: nullable(localeCode)})
	if err != nil {
		return nil, fmt.Errorf("store: đọc chuỗi: %w", err)
	}
	messages := make([]query.UIMessageDTO, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, query.UIMessageDTO{ID: row.ID, Namespace: row.Namespace, Key: row.Key, Locale: row.LocaleCode,
			DraftText: row.DraftText, PublishedText: row.PublishedText, PublishedAt: row.PublishedAt, UpdatedAt: row.UpdatedAt, Version: row.Version})
	}
	return messages, nil
}
