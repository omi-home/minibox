// Package app là tầng ứng dụng của service content: command/ (đổi trạng thái qua aggregate + UnitOfWork) và query/ (đọc
// chiếu thẳng DTO). Gói này khai port do app cần; tầng store và integrations cài đặt. Không pgx/HTTP/JWT trong chữ ký (spec §5.1).
package app

import (
	"context"
	"time"

	"minibox/services/content/internal/domain"
)

// PermissionMediaManage là quyền tải và quản lý media công khai (seed ở migration identity 0007).
const PermissionMediaManage = "content.media.manage"

// Kho media công khai (spec §7.1).
const (
	// MediaBucket là bucket của content; chỉ prefix MediaPublicPrefix đọc được ẩn danh (Caddy /media/*).
	MediaBucket = "content-media"
	// MediaPublicPrefix là prefix các bản công khai: key public/{sha256}.{đuôi} ↔ URL công khai /media/{sha256}.{đuôi}.
	MediaPublicPrefix = "public/"
)

// Clock trả thời điểm hiện tại; cmd truyền time.Now, test truyền đồng hồ giả.
type Clock func() time.Time

// UnitOfWork chạy work trong một transaction (uow.UnitOfWork thoả); repository và audit trong work dùng chung transaction
// qua ctx, commit một lần khi work trả nil.
type UnitOfWork interface {
	Do(ctx context.Context, work func(ctx context.Context) error) error
}

// MediaImageRepository lưu aggregate MediaImage; mọi method chạy trong UnitOfWork.Do.
type MediaImageRepository interface {
	// GetForUpdate tải và khoá ảnh tới hết transaction; trả domain.ErrMediaNotFound nếu không có.
	GetForUpdate(ctx context.Context, id string) (*domain.MediaImage, error)
	// Add lưu ảnh mới.
	Add(ctx context.Context, image *domain.MediaImage) error
	// Update lưu trạng thái ảnh đã tải nếu version trong DB vẫn bằng image.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, image *domain.MediaImage) error
}

// UploadSigner ký presigned PUT để client tải thẳng lên kho object (spec §7.1); contentType nằm trong chữ ký.
type UploadSigner interface {
	// PresignPut trả URL tuyệt đối trên địa chỉ công khai của kho, hết hạn lúc expiresAt.
	PresignPut(ctx context.Context, bucket, key, contentType string, expiresAt time.Time) (string, error)
}
