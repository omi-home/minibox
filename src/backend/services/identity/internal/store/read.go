package store

import (
	"context"

	"minibox/services/identity/internal/app/query"
	"minibox/services/identity/internal/domain"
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

// GetProfile cài query.ProfileReader.
func (reader *Reader) GetProfile(ctx context.Context, accountID string) (query.ProfileDTO, bool, error) {
	row, err := reader.queries.GetAccountProfile(ctx, accountID)
	if ok, err := found(err); !ok {
		return query.ProfileDTO{}, false, wrap("đọc hồ sơ", err)
	}
	return query.ProfileDTO{Kind: row.Kind, Email: valueOf(row.Email), Username: valueOf(row.Username), EmailVerified: row.EmailVerifiedAt != nil,
		FullName: valueOf(row.FullName), Phone: valueOf(row.Phone)}, true, nil
}

// ListAddresses cài query.ProfileReader.
func (reader *Reader) ListAddresses(ctx context.Context, accountID string) ([]query.AddressDTO, error) {
	rows, err := reader.queries.ListAddresses(ctx, accountID)
	if err != nil {
		return nil, wrap("đọc sổ địa chỉ", err)
	}
	addresses := make([]query.AddressDTO, 0, len(rows))
	for _, row := range rows {
		addresses = append(addresses, query.AddressDTO{ID: row.ID, IsDefault: row.IsDefault, Fields: domain.AddressFields{RecipientName: row.RecipientName,
			Phone: row.Phone, Line: row.Line, Ward: row.Ward, Province: row.Province}})
	}
	return addresses, nil
}
