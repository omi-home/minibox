// Package query chứa các truy vấn của service content: DTO + handler, đọc qua port chiếu thẳng DTO (không dựng aggregate).
package query

import (
	"context"

	"minibox/pkg/authz"
	"minibox/services/content/internal/app"
)

// MediaRenditionDTO là một bản công khai của ảnh.
type MediaRenditionDTO struct {
	Width  int32
	Height int32
	// Format là avif, webp hoặc jpeg.
	Format string
	// Path là đường dẫn công khai qua Caddy: /media/{sha256}.{đuôi}.
	Path string
	Size int64
}

// MediaImageDTO là ảnh cho quản trị: trạng thái, kích thước gốc (nil khi chưa ready) và các bản công khai theo chiều rộng tăng dần.
type MediaImageDTO struct {
	ID           string
	FileName     string
	Status       string
	RejectReason *string
	Width        *int32
	Height       *int32
	Renditions   []MediaRenditionDTO
}

// MediaReader đọc ảnh cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type MediaReader interface {
	// GetMediaImage trả domain.ErrMediaNotFound nếu không có.
	GetMediaImage(ctx context.Context, id string) (MediaImageDTO, error)
}

// Media là handler truy vấn ảnh công khai.
type Media struct {
	reader MediaReader
}

// NewMedia ghép handler từ port đọc (gọi ở cmd/content).
func NewMedia(reader MediaReader) *Media {
	return &Media{reader: reader}
}

// Get trả trạng thái và các bản công khai của ảnh id. Lỗi: authz.ErrForbidden nếu thiếu app.PermissionMediaManage;
// domain.ErrMediaNotFound.
func (handler *Media) Get(ctx context.Context, id string) (MediaImageDTO, error) {
	if err := authz.Ensure(ctx, app.PermissionMediaManage, ""); err != nil {
		return MediaImageDTO{}, err
	}
	return handler.reader.GetMediaImage(ctx, id)
}
