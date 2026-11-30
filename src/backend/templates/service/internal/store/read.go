package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minibox/templates/service/internal/app/query"
	"minibox/templates/service/internal/domain"
	"minibox/templates/service/internal/store/db"
)

// Reader cài các port đọc của app/query bằng read query sqlc chiếu thẳng DTO, chạy trên pool ngoài transaction.
type Reader struct {
	queries *db.Queries
}

// NewReader tạo Reader trên database (pool role <svc>_app; *pgxpool.Pool thoả db.DBTX).
func NewReader(database db.DBTX) *Reader {
	return &Reader{queries: db.New(database)}
}

// GetSample cài query.SampleReader; không có → domain.ErrSampleNotFound.
func (reader *Reader) GetSample(ctx context.Context, id string) (query.SampleDTO, error) {
	row, err := reader.queries.GetSample(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return query.SampleDTO{}, domain.ErrSampleNotFound
	}
	if err != nil {
		return query.SampleDTO{}, fmt.Errorf("store: đọc sample: %w", err)
	}
	return query.SampleDTO{ID: row.ID, Name: row.Name, Version: row.Version}, nil
}
