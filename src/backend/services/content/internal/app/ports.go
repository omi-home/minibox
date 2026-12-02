// Package app là tầng ứng dụng của service content: command/ (đổi trạng thái qua aggregate + UnitOfWork) và query/ (đọc
// chiếu thẳng DTO). Gói này khai port do app cần; tầng store và integrations cài đặt. Không pgx/HTTP/JWT trong chữ ký (spec §5.1).
package app

import (
	"context"
	"io"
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
	// NextProcessing khoá (bỏ qua dòng đang bị khoá) và trả ảnh đang chờ xử lý cũ nhất có id ngoài skip; nil nếu không còn.
	NextProcessing(ctx context.Context, skip []string) (*domain.MediaImage, error)
	// Add lưu ảnh mới.
	Add(ctx context.Context, image *domain.MediaImage) error
	// Update lưu trạng thái ảnh đã tải (kèm kết quả xử lý và các bản công khai khi ready) nếu version trong DB vẫn bằng
	// image.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, image *domain.MediaImage) error
}

// MediaImageProcessor là bộ xử lý ảnh (libvips, bộ giả cho test): xoay theo EXIF, thu nhỏ, mã hoá lại AVIF/WebP/JPEG, bỏ
// toàn bộ metadata (EXIF/GPS, XMP, IPTC, ICC).
type MediaImageProcessor interface {
	// Process sinh các bản công khai từ ảnh gốc original (đã đạt kiểm định dạng + mã độc) theo từng chiều rộng widths; chiều
	// rộng lớn hơn ảnh gốc gộp về chiều rộng gốc. Ảnh hỏng hoặc vượt MediaMaxPixels trả ProcessedImage.RejectReason, không lỗi;
	// lỗi chỉ là lỗi hạ tầng (thử lại sau).
	Process(original []byte, widths []int) (ProcessedImage, error)
}

// Tham số xử lý ảnh công khai (spec §7.1).
const (
	// MediaMaxPixels là số điểm ảnh tối đa của ảnh gốc: chặn ảnh nén cực mạnh làm cạn bộ nhớ khi giải mã.
	MediaMaxPixels = 50_000_000
)

// MediaWidths là các chiều rộng sinh sẵn (px), không phóng to quá ảnh gốc.
var MediaWidths = []int{320, 640, 1024, 1600}

// EncodedImage là một bản ảnh đã mã hoá lại, không còn metadata.
type EncodedImage struct {
	Width  int
	Height int
	// Format là avif, webp hoặc jpeg.
	Format string
	// Extension là đuôi file: avif, webp, jpg.
	Extension   string
	ContentType string
	Content     []byte
}

// ProcessedImage là kết quả xử lý ảnh gốc: RejectReason rỗng = thành công, Width/Height là kích thước gốc sau khi xoay theo
// EXIF, Renditions theo chiều rộng tăng dần × định dạng.
type ProcessedImage struct {
	// RejectReason là domain.RejectUndecodable hoặc domain.RejectTooLarge khi không xử lý được.
	RejectReason string
	Width        int
	Height       int
	Renditions   []EncodedImage
}

// ObjectStorage là thao tác trên kho object mà bước kiểm + xử lý ảnh cần; lỗi là lỗi hạ tầng (thử lại sau).
type ObjectStorage interface {
	// Size trả dung lượng object; found = false nếu không có.
	Size(ctx context.Context, bucket, key string) (size int64, found bool, err error)
	// Open mở luồng đọc object đã có; người gọi Close.
	Open(ctx context.Context, bucket, key string) (io.ReadCloser, error)
	// Move chuyển object sang key khác trong cùng bucket (copy rồi xoá bản gốc).
	Move(ctx context.Context, bucket, fromKey, toKey string) error
	// Delete xoá object (không có thì thôi).
	Delete(ctx context.Context, bucket, key string) error
	// Put ghi content vào bucket/key với Content-Type contentType (ghi đè nếu đã có).
	Put(ctx context.Context, bucket, key, contentType string, content []byte) error
}

// MalwareScanner quét mã độc (ClamAV, bộ giả cho dev/test).
type MalwareScanner interface {
	// Scan đọc content tới hết; clean = false kèm tên chữ ký khi phát hiện. Lỗi = bộ quét không dùng được (thử lại sau).
	Scan(ctx context.Context, content io.Reader) (clean bool, signature string, err error)
}

// UploadSigner ký presigned PUT để client tải thẳng lên kho object (spec §7.1); contentType nằm trong chữ ký.
type UploadSigner interface {
	// PresignPut trả URL tuyệt đối trên địa chỉ công khai của kho, hết hạn lúc expiresAt.
	PresignPut(ctx context.Context, bucket, key, contentType string, expiresAt time.Time) (string, error)
}
