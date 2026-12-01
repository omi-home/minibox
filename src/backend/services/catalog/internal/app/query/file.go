package query

import (
	"context"
	"time"

	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// UploadView là trạng thái upload cho trang quản trị; Size là dung lượng đã khai, RejectReason/Sha256 rỗng = không có.
type UploadView struct {
	ID           string
	Purpose      string
	FileName     string
	ContentType  string
	Size         int64
	Status       string
	RejectReason string
	Sha256       string
	CreatedAt    time.Time
}

// DigitalFileView là file số cho trang quản trị: phiên bản theo số tăng dần; Source/License nil = chưa khai/không bán file;
// Version gửi lại khi thêm phiên bản hoặc đặt quyền.
type DigitalFileView struct {
	ID        string
	ProductID string
	VariantID string
	Name      string
	Version   int64
	Versions  []domain.FileVersion
	Source    *domain.FileSource
	License   *domain.SaleLicense
}

// FileReader là port đọc upload và file số (store cài).
type FileReader interface {
	// Upload trả trạng thái upload.
	Upload(ctx context.Context, id string) (view UploadView, found bool, err error)
	// ProductFiles trả file số của sản phẩm theo thứ tự tạo (rỗng nếu không có).
	ProductFiles(ctx context.Context, productID string) ([]DigitalFileView, error)
}

// Files là handler truy vấn upload và file số.
type Files struct {
	reader FileReader
}

// NewFiles ghép handler từ port đọc (gọi ở cmd/catalog).
func NewFiles(reader FileReader) *Files { return &Files{reader: reader} }

// Upload trả trạng thái upload. Lỗi: authz.ErrForbidden (cần app.PermissionFileManage); domain.ErrUploadNotFound.
func (handler *Files) Upload(ctx context.Context, id string) (UploadView, error) {
	return read(ctx, app.PermissionFileManage, domain.ErrUploadNotFound, func() (UploadView, bool, error) { return handler.reader.Upload(ctx, id) })
}

// ProductFiles trả file số của sản phẩm kèm mọi phiên bản (rỗng nếu chưa có). Lỗi: authz.ErrForbidden (cần app.PermissionFileManage).
func (handler *Files) ProductFiles(ctx context.Context, productID string) ([]DigitalFileView, error) {
	return read(ctx, app.PermissionFileManage, nil, func() ([]DigitalFileView, bool, error) {
		files, err := handler.reader.ProductFiles(ctx, productID)
		return files, true, err
	})
}

// ProductMediaView là bộ media của sản phẩm cho trang quản trị: ảnh công khai và asset xem trước theo thứ tự (alt sắp theo
// locale); Version = 0 khi sản phẩm chưa có bộ media.
type ProductMediaView struct {
	Version  int64
	Media    []domain.ProductMedia
	Previews []domain.ProductPreview
}

// GalleryReader là port đọc bộ media (store cài).
type GalleryReader interface {
	// ProductMedia trả bộ media (rỗng, version 0 nếu chưa có); found = false nếu không có sản phẩm.
	ProductMedia(ctx context.Context, productID string) (view ProductMediaView, found bool, err error)
}

// Galleries là handler truy vấn bộ media của sản phẩm.
type Galleries struct {
	reader GalleryReader
}

// NewGalleries ghép handler từ port đọc (gọi ở cmd/catalog).
func NewGalleries(reader GalleryReader) *Galleries { return &Galleries{reader: reader} }

// ProductMedia trả bộ media. Lỗi: authz.ErrForbidden (cần app.PermissionProductManage); domain.ErrProductNotFound.
func (handler *Galleries) ProductMedia(ctx context.Context, productID string) (ProductMediaView, error) {
	return read(ctx, app.PermissionProductManage, domain.ErrProductNotFound, func() (ProductMediaView, bool, error) {
		return handler.reader.ProductMedia(ctx, productID)
	})
}
