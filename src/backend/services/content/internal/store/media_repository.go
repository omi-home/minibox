package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minibox/pkg/uow"
	"minibox/services/content/internal/domain"
	"minibox/services/content/internal/store/db"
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

// MediaImageRepository cài app.MediaImageRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type MediaImageRepository struct{}

// GetForUpdate tải ảnh bằng SELECT … FOR UPDATE; không có → domain.ErrMediaNotFound.
func (MediaImageRepository) GetForUpdate(ctx context.Context, id string) (*domain.MediaImage, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetMediaImageForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrMediaNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải ảnh: %w", err)
	}
	return domain.RestoreMediaImage(row.ID, row.FileName, row.Kind, row.DeclaredSize, row.Status, row.CreatedBy, row.CreatedAt,
		row.UpdatedAt, row.Version), nil
}

// Add chèn ảnh mới.
func (MediaImageRepository) Add(ctx context.Context, image *domain.MediaImage) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertMediaImage(ctx, db.InsertMediaImageParams{ID: image.ID(), FileName: image.FileName(), Kind: image.Kind(),
		DeclaredSize: image.DeclaredSize(), Status: image.Status(), CreatedBy: image.CreatedBy(), CreatedAt: image.CreatedAt(),
		UpdatedAt: image.UpdatedAt(), Version: image.Version()}); err != nil {
		return fmt.Errorf("store: thêm ảnh: %w", err)
	}
	return nil
}

// Update lưu trạng thái mới khi version trong DB vẫn bằng image.Version() (tăng version); lệch → domain.ErrVersionConflict.
func (MediaImageRepository) Update(ctx context.Context, image *domain.MediaImage) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateMediaImageStatus(ctx, db.UpdateMediaImageStatusParams{ID: image.ID(), Status: image.Status(),
		UpdatedAt: image.UpdatedAt(), Version: image.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật ảnh: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}
