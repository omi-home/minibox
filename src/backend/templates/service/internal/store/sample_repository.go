package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minibox/pkg/uow"
	"minibox/templates/service/internal/domain"
	"minibox/templates/service/internal/store/db"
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

// SampleRepository cài app.SampleRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type SampleRepository struct{}

// GetForUpdate tải sample bằng SELECT … FOR UPDATE; không có → domain.ErrSampleNotFound.
func (SampleRepository) GetForUpdate(ctx context.Context, id string) (*domain.Sample, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetSampleForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrSampleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải sample: %w", err)
	}
	return domain.RestoreSample(row.ID, row.Name, row.Version), nil
}

// Add chèn sample mới.
func (SampleRepository) Add(ctx context.Context, sample *domain.Sample) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertSample(ctx, db.InsertSampleParams{ID: sample.ID(), Name: sample.Name(), Version: sample.Version()}); err != nil {
		return fmt.Errorf("store: thêm sample: %w", err)
	}
	return nil
}

// Update lưu tên mới khi version trong DB vẫn bằng sample.Version() (tăng version); lệch → domain.ErrVersionConflict.
func (SampleRepository) Update(ctx context.Context, sample *domain.Sample) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateSample(ctx, db.UpdateSampleParams{ID: sample.ID(), Name: sample.Name(), Version: sample.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật sample: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}
