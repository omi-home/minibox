package domain

import (
	"regexp"
	"slices"
)

// Giới hạn bộ media của sản phẩm (khớp CHECK ở product_media_alt).
const (
	GalleryMaxItems   = 50
	MediaAltMaxLength = 300
)

// PreviewBucket là bucket chứa asset xem trước 3D đã tối ưu (spec §7.1), tách khỏi catalog-files của file in.
const PreviewBucket = "catalog-preview"

// ProductGalleryAggregateType là AggregateType của mọi event của ProductGallery.
const ProductGalleryAggregateType = "ProductGallery"

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ProductMedia là tham chiếu một ảnh công khai (MediaImage của service content, không FK xuyên service); VariantID rỗng = ảnh
// chung của sản phẩm; Alt theo locale có DefaultLocale. Thứ tự hiển thị là vị trí trong danh sách.
type ProductMedia struct {
	MediaID   string          `json:"mediaId"`
	VariantID string          `json:"variantId,omitempty"`
	Alt       []LocalizedText `json:"alt"`
}

// ProductPreview là asset xem trước 3D chỉ định bằng mã băm: key luôn là preview/{sha256}.glb ở PreviewBucket, nên không thể
// trỏ tới file in (files/{uploadId} ở catalog-files). VariantID rỗng = cả sản phẩm.
type ProductPreview struct {
	Sha256    string `json:"sha256"`
	VariantID string `json:"variantId,omitempty"`
}

// PreviewKey trả key của asset xem trước theo mã băm sha256: preview/{sha256}.glb.
func PreviewKey(sha256 string) string { return "preview/" + sha256 + ".glb" }

// ProductGallery là bộ media của sản phẩm (BRD §4.2, spec §7.1), id = id sản phẩm, bảng product_gallery: ảnh công khai có thứ
// tự (product_media, product_media_alt) và asset xem trước 3D (product_preview).
type ProductGallery struct {
	productID string
	version   int64
	media     []ProductMedia
	previews  []ProductPreview
	events
}

// ProductMediaPayload là payload audit của ProductMediaChanged.
type ProductMediaPayload struct {
	ProductID string   `json:"productId"`
	MediaIDs  []string `json:"mediaIds"`
}

// ProductPreviewsPayload là payload audit của ProductPreviewsChanged.
type ProductPreviewsPayload struct {
	ProductID string   `json:"productId"`
	Keys      []string `json:"keys"`
}

// NewProductGallery tạo bộ media trống cho sản phẩm productID (app đã kiểm sản phẩm tồn tại).
func NewProductGallery(productID string) *ProductGallery {
	return &ProductGallery{productID: productID}
}

// RestoreProductGallery dựng lại bộ media đã lưu; chỉ repository ở tầng store dùng.
func RestoreProductGallery(productID string, version int64, media []ProductMedia, previews []ProductPreview) *ProductGallery {
	return &ProductGallery{productID: productID, version: version, media: media, previews: previews}
}

// SetMedia thay toàn bộ ảnh công khai (thứ tự = thứ tự mảng), ghi nhận ProductMediaChanged. variantIDs là biến thể của sản
// phẩm. Lỗi: ErrProductMediaInvalid (quá GalleryMaxItems, thiếu id media, alt sai hoặc thiếu DefaultLocale);
// ErrProductMediaVariantNotInProduct.
func (gallery *ProductGallery) SetMedia(items []ProductMedia, variantIDs []string) error {
	if len(items) > GalleryMaxItems {
		return ErrProductMediaInvalid
	}
	clean := make([]ProductMedia, 0, len(items))
	mediaIDs := make([]string, 0, len(items))
	for _, item := range items {
		alt, ok := cleanLocalizedTexts(item.Alt, MediaAltMaxLength)
		if item.MediaID == "" || !ok || len(alt) == 0 {
			return ErrProductMediaInvalid
		}
		if item.VariantID != "" && !slices.Contains(variantIDs, item.VariantID) {
			return ErrProductMediaVariantNotInProduct
		}
		clean = append(clean, ProductMedia{MediaID: item.MediaID, VariantID: item.VariantID, Alt: alt})
		mediaIDs = append(mediaIDs, item.MediaID)
	}
	gallery.media = clean
	gallery.record("ProductMediaChanged", ProductGalleryAggregateType, gallery.productID, ProductMediaPayload{ProductID: gallery.productID, MediaIDs: mediaIDs})
	return nil
}

// SetPreviews thay toàn bộ asset xem trước 3D (chỉ nhận SHA-256 hex thường, không nhận key hay đường dẫn), ghi nhận
// ProductPreviewsChanged. Lỗi: ErrProductPreviewInvalid; ErrProductMediaVariantNotInProduct.
func (gallery *ProductGallery) SetPreviews(previews []ProductPreview, variantIDs []string) error {
	if len(previews) > GalleryMaxItems || slices.ContainsFunc(previews, func(preview ProductPreview) bool { return !sha256Pattern.MatchString(preview.Sha256) }) {
		return ErrProductPreviewInvalid
	}
	keys := make([]string, 0, len(previews))
	for _, preview := range previews {
		if preview.VariantID != "" && !slices.Contains(variantIDs, preview.VariantID) {
			return ErrProductMediaVariantNotInProduct
		}
		keys = append(keys, PreviewKey(preview.Sha256))
	}
	gallery.previews = slices.Clone(previews)
	gallery.record("ProductPreviewsChanged", ProductGalleryAggregateType, gallery.productID, ProductPreviewsPayload{ProductID: gallery.productID, Keys: keys})
	return nil
}

// ProductID trả sản phẩm (id của bộ media).
func (gallery *ProductGallery) ProductID() string { return gallery.productID }

// Version trả phiên bản đã lưu (0 = chưa lưu).
func (gallery *ProductGallery) Version() int64 { return gallery.version }

// Media trả ảnh công khai theo thứ tự (bản sao).
func (gallery *ProductGallery) Media() []ProductMedia { return slices.Clone(gallery.media) }

// Previews trả asset xem trước theo thứ tự (bản sao).
func (gallery *ProductGallery) Previews() []ProductPreview { return slices.Clone(gallery.previews) }
