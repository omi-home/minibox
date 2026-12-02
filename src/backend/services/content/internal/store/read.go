package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"minibox/services/content/internal/app"
	"minibox/services/content/internal/app/query"
	"minibox/services/content/internal/domain"
	"minibox/services/content/internal/store/db"
)

// Reader cài các port đọc của app/query bằng read query sqlc chiếu thẳng DTO, chạy trên pool ngoài transaction.
type Reader struct {
	queries *db.Queries
}

// NewReader tạo Reader trên database (pool role content_app; *pgxpool.Pool thoả db.DBTX).
func NewReader(database db.DBTX) *Reader {
	return &Reader{queries: db.New(database)}
}

// GetMediaImage cài query.MediaReader: ảnh kèm các bản công khai theo chiều rộng tăng dần, key public/x đổi thành đường dẫn
// /media/x; không có → domain.ErrMediaNotFound.
func (reader *Reader) GetMediaImage(ctx context.Context, id string) (query.MediaImageDTO, error) {
	row, err := reader.queries.GetMediaImage(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return query.MediaImageDTO{}, domain.ErrMediaNotFound
	}
	if err != nil {
		return query.MediaImageDTO{}, fmt.Errorf("store: đọc ảnh: %w", err)
	}
	renditions, err := reader.queries.ListMediaRenditions(ctx, id)
	if err != nil {
		return query.MediaImageDTO{}, fmt.Errorf("store: đọc bản công khai: %w", err)
	}
	image := query.MediaImageDTO{ID: row.ID, FileName: row.FileName, Status: row.Status, RejectReason: optionalText(row.RejectReason),
		Width: optionalInteger(row.Width), Height: optionalInteger(row.Height), Renditions: make([]query.MediaRenditionDTO, 0, len(renditions))}
	for _, rendition := range renditions {
		image.Renditions = append(image.Renditions, query.MediaRenditionDTO{Width: rendition.Width, Height: rendition.Height,
			Format: rendition.Format, Path: "/media/" + strings.TrimPrefix(rendition.Key, app.MediaPublicPrefix), Size: rendition.Size})
	}
	return image, nil
}

func optionalText(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func optionalInteger(value pgtype.Int4) *int32 {
	if !value.Valid {
		return nil
	}
	return &value.Int32
}
