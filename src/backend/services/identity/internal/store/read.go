package store

import (
	"context"

	"minibox/services/identity/internal/app/query"
	"minibox/services/identity/internal/store/db"
)

// Reader cài các port đọc của app/query bằng read query sqlc chiếu thẳng DTO, chạy trên pool ngoài transaction.
type Reader struct {
	queries *db.Queries
}

// NewReader tạo Reader trên database (pool role identity_app; *pgxpool.Pool thoả db.DBTX).
func NewReader(database db.DBTX) *Reader {
	return &Reader{queries: db.New(database)}
}

// GetPreferences cài query.PreferencesReader.
func (reader *Reader) GetPreferences(ctx context.Context, accountID string) (query.PreferencesDTO, bool, error) {
	row, err := reader.queries.GetAccountPreferences(ctx, accountID)
	if ok, err := found(err); !ok {
		return query.PreferencesDTO{}, false, wrap("đọc tùy chọn", err)
	}
	return query.PreferencesDTO{Locale: valueOf(row.Locale), TimeZone: row.TimeZone}, true, nil
}
