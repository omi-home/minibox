package command

import (
	"context"
	"errors"
	"slices"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// CreateDigitalFileInput tạo file số của sản phẩm (VariantID rỗng = cả sản phẩm) với phiên bản 1 là UploadID.
type CreateDigitalFileInput struct {
	ProductID string
	VariantID string
	Name      string
	UploadID  string
}

// AddFileVersionInput thêm phiên bản UploadID cho file ở phiên bản bản ghi client đang có.
type AddFileVersionInput struct {
	FileID   string
	UploadID string
	Version  int64
}

// SetFileRightsInput thay hồ sơ nguồn và giấy phép bán (nil = không bán file) của file ở phiên bản client đang có.
type SetFileRightsInput struct {
	FileID  string
	Source  domain.FileSource
	License *domain.SaleLicense
	Version int64
}

// DigitalFiles là handler lệnh file số (BRD §4.2).
type DigitalFiles struct {
	unitOfWork app.UnitOfWork
	files      app.DigitalFileRepository
	products   app.ProductRepository
	uploads    app.UploadRepository
	evidence   app.ProductEvidence
	now        app.Clock
}

// DigitalFilePorts là các port DigitalFiles cần.
type DigitalFilePorts struct {
	UnitOfWork app.UnitOfWork
	Files      app.DigitalFileRepository
	Products   app.ProductRepository
	Uploads    app.UploadRepository
	Evidence   app.ProductEvidence
	Now        app.Clock
}

// NewDigitalFiles ghép handler từ các port (gọi ở cmd/catalog).
func NewDigitalFiles(ports DigitalFilePorts) *DigitalFiles {
	return &DigitalFiles{unitOfWork: ports.UnitOfWork, files: ports.Files, products: ports.Products, uploads: ports.Uploads, evidence: ports.Evidence,
		now: ports.Now}
}

// Create tạo file số; trả id mới (gửi lặp cùng Idempotency-Key trả lại id lần đầu). Lỗi: authz.ErrForbidden;
// domain.ErrProductNotFound; domain.ErrDigitalFileVariantNotInProduct; domain.ErrDigitalFileUploadNotReady;
// domain.ErrDigitalFileUploadAlreadyUsed; lỗi của domain.NewDigitalFile.
func (handler *DigitalFiles) Create(ctx context.Context, input CreateDigitalFileInput) (string, error) {
	if err := authz.Ensure(ctx, app.PermissionFileManage, ""); err != nil {
		return "", err
	}
	var id string
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, input.ProductID)
		if err != nil {
			return err
		}
		if input.VariantID != "" && !slices.ContainsFunc(product.Variants(), func(variant domain.Variant) bool { return variant.ID == input.VariantID }) {
			return domain.ErrDigitalFileVariantNotInProduct
		}
		upload, err := handler.usableUpload(ctx, input.UploadID)
		if err != nil {
			return err
		}
		file, err := domain.NewDigitalFile(newID(), product.ID(), input.VariantID, input.Name, upload, actor(ctx), handler.now())
		if err != nil {
			return err
		}
		if err := handler.files.Add(ctx, file); err != nil {
			return err
		}
		id = file.ID()
		return writeEvents(ctx, file.PullEvents())
	})
	return id, err
}

// AddVersion thêm phiên bản mới (bản cũ giữ nguyên); trả số phiên bản mới. Lỗi: authz.ErrForbidden; domain.ErrDigitalFileNotFound;
// domain.ErrDigitalFileUploadNotReady; domain.ErrDigitalFileUploadAlreadyUsed; domain.ErrVersionConflict.
func (handler *DigitalFiles) AddVersion(ctx context.Context, input AddFileVersionInput) (int32, error) {
	if err := authz.Ensure(ctx, app.PermissionFileManage, ""); err != nil {
		return 0, err
	}
	var number int32
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		file, err := handler.files.GetForUpdate(ctx, input.FileID)
		if err != nil {
			return err
		}
		if file.Version() != input.Version {
			return domain.ErrVersionConflict
		}
		upload, err := handler.usableUpload(ctx, input.UploadID)
		if err != nil {
			return err
		}
		if number, err = file.AddVersion(upload, actor(ctx), handler.now()); err != nil {
			return err
		}
		if err := handler.files.Update(ctx, file); err != nil {
			return err
		}
		return writeEvents(ctx, file.PullEvents())
	})
	return number, err
}

// SetRights thay hồ sơ nguồn và giấy phép bán kèm file. Tệp bằng chứng phải là upload evidence đã đạt kiểm; tệp mới gắn phải do
// người gọi tải lên (finding 595.58), tệp đang gắn thì giữ được. Lỗi: authz.ErrForbidden; domain.ErrDigitalFileNotFound;
// domain.ErrFileEvidenceInvalid; lỗi của DigitalFile.SetRights; domain.ErrVersionConflict.
func (handler *DigitalFiles) SetRights(ctx context.Context, input SetFileRightsInput) error {
	if err := authz.Ensure(ctx, app.PermissionFileManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		file, err := handler.files.GetForUpdate(ctx, input.FileID)
		if err != nil {
			return err
		}
		if file.Version() != input.Version {
			return domain.ErrVersionConflict
		}
		if evidence := input.Source.EvidenceUploadID; evidence != "" {
			owner := actor(ctx)
			if current := file.Source(); current != nil && current.EvidenceUploadID == evidence {
				owner = ""
			}
			ready, err := handler.evidence.EvidenceReady(ctx, []string{evidence}, owner)
			if err != nil {
				return err
			}
			if !ready {
				return domain.ErrFileEvidenceInvalid
			}
		}
		if err := file.SetRights(input.Source, input.License); err != nil {
			return err
		}
		if err := handler.files.Update(ctx, file); err != nil {
			return err
		}
		return writeEvents(ctx, file.PullEvents())
	})
}

// usableUpload tải upload chưa thuộc phiên bản file nào; không có trả domain.ErrDigitalFileUploadNotReady, đã dùng trả
// domain.ErrDigitalFileUploadAlreadyUsed (trạng thái/mục đích do aggregate kiểm).
func (handler *DigitalFiles) usableUpload(ctx context.Context, id string) (*domain.FileUpload, error) {
	upload, err := handler.uploads.Get(ctx, id)
	if errors.Is(err, domain.ErrUploadNotFound) {
		return nil, domain.ErrDigitalFileUploadNotReady
	}
	if err != nil {
		return nil, err
	}
	used, err := handler.files.UploadUsed(ctx, id)
	if err != nil {
		return nil, err
	}
	if used {
		return nil, domain.ErrDigitalFileUploadAlreadyUsed
	}
	return upload, nil
}
