package command

import (
	"context"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// SetProductMediaInput thay ảnh công khai của sản phẩm (thứ tự = thứ tự mảng) ở phiên bản bộ media client đang có (0 = chưa có).
type SetProductMediaInput struct {
	ProductID string
	Media     []domain.ProductMedia
	Version   int64
}

// SetProductPreviewsInput thay asset xem trước 3D của sản phẩm ở phiên bản bộ media client đang có (0 = chưa có).
type SetProductPreviewsInput struct {
	ProductID string
	Previews  []domain.ProductPreview
	Version   int64
}

// Galleries là handler lệnh bộ media của sản phẩm (BRD §4.2, spec §7.1).
type Galleries struct {
	unitOfWork app.UnitOfWork
	products   app.ProductRepository
	galleries  app.GalleryRepository
}

// NewGalleries ghép handler từ các port (gọi ở cmd/catalog).
func NewGalleries(unitOfWork app.UnitOfWork, products app.ProductRepository, galleries app.GalleryRepository) *Galleries {
	return &Galleries{unitOfWork: unitOfWork, products: products, galleries: galleries}
}

// SetMedia thay ảnh công khai; tạo bộ media ở lần đầu (khi đó bỏ qua Version). Lỗi: authz.ErrForbidden; domain.ErrProductNotFound;
// lỗi của ProductGallery.SetMedia; domain.ErrVersionConflict.
func (handler *Galleries) SetMedia(ctx context.Context, input SetProductMediaInput) error {
	return handler.change(ctx, input.ProductID, input.Version, func(gallery *domain.ProductGallery, variantIDs []string) error {
		return gallery.SetMedia(input.Media, variantIDs)
	})
}

// SetPreviews thay asset xem trước; tạo bộ media ở lần đầu. Lỗi: authz.ErrForbidden; domain.ErrProductNotFound; lỗi của
// ProductGallery.SetPreviews; domain.ErrVersionConflict.
func (handler *Galleries) SetPreviews(ctx context.Context, input SetProductPreviewsInput) error {
	return handler.change(ctx, input.ProductID, input.Version, func(gallery *domain.ProductGallery, variantIDs []string) error {
		return gallery.SetPreviews(input.Previews, variantIDs)
	})
}

func (handler *Galleries) change(ctx context.Context, productID string, version int64, apply func(*domain.ProductGallery, []string) error) error {
	if err := authz.Ensure(ctx, app.PermissionProductManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, productID)
		if err != nil {
			return err
		}
		gallery, found, err := handler.galleries.GetForUpdate(ctx, product.ID())
		if err != nil {
			return err
		}
		if !found {
			gallery = domain.NewProductGallery(product.ID())
		} else if gallery.Version() != version {
			return domain.ErrVersionConflict
		}
		variantIDs := make([]string, 0, len(product.Variants()))
		for _, variant := range product.Variants() {
			variantIDs = append(variantIDs, variant.ID)
		}
		if err := apply(gallery, variantIDs); err != nil {
			return err
		}
		if found {
			err = handler.galleries.Update(ctx, gallery)
		} else {
			err = handler.galleries.Add(ctx, gallery)
		}
		if err != nil {
			return err
		}
		return writeEvents(ctx, gallery.PullEvents())
	})
}
