// Package query chứa các truy vấn của service content: DTO + handler, đọc qua port chiếu thẳng DTO (không dựng aggregate).
package query

import (
	"context"

	"minibox/pkg/authz"
	"minibox/services/content/internal/app"
	"minibox/services/content/internal/domain"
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

// PublicMediaDTO là ảnh đã xử lý xong cho shop: kích thước gốc và các bản công khai theo chiều rộng tăng dần.
type PublicMediaDTO struct {
	ID         string
	Width      int32
	Height     int32
	Renditions []MediaRenditionDTO
}

// PublicMediaMaxIDs là số id tối đa một lần hỏi ảnh công khai.
const PublicMediaMaxIDs = 50

// MediaReader đọc ảnh cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type MediaReader interface {
	// GetMediaImage trả domain.ErrMediaNotFound nếu không có.
	GetMediaImage(ctx context.Context, id string) (MediaImageDTO, error)
	// ListReadyMedia trả ảnh ready trong ids (id không có/chưa ready bị bỏ), thứ tự bất kỳ.
	ListReadyMedia(ctx context.Context, ids []string) ([]PublicMediaDTO, error)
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

// Public trả các bản công khai của ảnh ready trong ids (công khai, không kiểm quyền; id không có/chưa ready bị bỏ).
// Lỗi: domain.ErrMediaIDsInvalid nếu ids rỗng hoặc quá PublicMediaMaxIDs.
func (handler *Media) Public(ctx context.Context, ids []string) ([]PublicMediaDTO, error) {
	if len(ids) == 0 || len(ids) > PublicMediaMaxIDs {
		return nil, domain.ErrMediaIDsInvalid
	}
	return handler.reader.ListReadyMedia(ctx, ids)
}
