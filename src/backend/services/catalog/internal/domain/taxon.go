package domain

import (
	"slices"
	"time"
)

// Loại của Taxon (giá trị cột taxon.kind).
const (
	// TaxonKindCollection: bộ sưu tập (trang tuyển chọn có URL riêng).
	TaxonKindCollection = "collection"
	// TaxonKindTag: thẻ.
	TaxonKindTag = "tag"
)

// IsValidTaxonKind báo kind là TaxonKindCollection hoặc TaxonKindTag.
func IsValidTaxonKind(kind string) bool { return kind == TaxonKindCollection || kind == TaxonKindTag }

// TaxonAggregateType là AggregateType của mọi event của Taxon.
const TaxonAggregateType = "Taxon"

var taxonTranslationErrors = translationErrors{invalid: ErrTaxonTranslationInvalid, defaultMissing: ErrTaxonDefaultTranslationMissing}

// Taxon là bộ sưu tập hoặc thẻ (bảng taxon, BR-CAT-01): độc lập với cây danh mục, một sản phẩm thuộc nhiều taxon
// (product_taxon); tên/mô tả/slug theo locale (taxon_translation), slug cũ ở taxon_slug_history để redirect 301. Hai loại
// chung một aggregate vì cùng hình dạng; slug duy nhất theo locale trên cả hai loại; loại không đổi sau khi tạo. Kết thúc bằng
// xóa mềm.
type Taxon struct {
	id         string
	kind       string
	sortOrder  int32
	archivedAt *time.Time
	version    int64
	pages
	events
}

// TaxonPayload là payload audit của TaxonCreated/TaxonUpdated.
type TaxonPayload struct {
	TaxonID      string        `json:"taxonId"`
	Kind         string        `json:"kind,omitempty"`
	SortOrder    int32         `json:"sortOrder"`
	Translations []Translation `json:"translations"`
}

// NewTaxon tạo bộ sưu tập/thẻ id (UUIDv7 do app sinh), ghi nhận TaxonCreated.
// Lỗi: ErrTaxonKindInvalid, ErrTaxonTranslationInvalid, ErrTaxonDefaultTranslationMissing.
func NewTaxon(id, kind string, sortOrder int32, texts []Translation) (*Taxon, error) {
	if !IsValidTaxonKind(kind) {
		return nil, ErrTaxonKindInvalid
	}
	clean, err := cleanTranslations(texts, taxonTranslationErrors)
	if err != nil {
		return nil, err
	}
	taxon := &Taxon{id: id, kind: kind, sortOrder: sortOrder, pages: pages{translations: clean}}
	taxon.record("TaxonCreated", TaxonAggregateType, id, TaxonPayload{TaxonID: id, Kind: kind, SortOrder: sortOrder, Translations: clean})
	return taxon, nil
}

// RestoreTaxon dựng lại taxon đã lưu; chỉ repository ở tầng store dùng, không kiểm lại bất biến.
func RestoreTaxon(id, kind string, sortOrder int32, archivedAt *time.Time, version int64, translations []Translation, slugHistory []SlugRedirect) *Taxon {
	return &Taxon{id: id, kind: kind, sortOrder: sortOrder, archivedAt: archivedAt, version: version,
		pages: pages{translations: translations, slugHistory: slugHistory}}
}

// Update thay thứ tự và toàn bộ bản dịch (slug đổi hoặc locale bị bỏ thì slug cũ vào lịch sử), ghi nhận TaxonUpdated.
// Lỗi (taxon giữ nguyên): ErrTaxonArchived, ErrTaxonTranslationInvalid, ErrTaxonDefaultTranslationMissing.
func (taxon *Taxon) Update(sortOrder int32, texts []Translation, now time.Time) error {
	if taxon.archivedAt != nil {
		return ErrTaxonArchived
	}
	clean, err := cleanTranslations(texts, taxonTranslationErrors)
	if err != nil {
		return err
	}
	taxon.replace(clean, now)
	taxon.sortOrder = sortOrder
	taxon.record("TaxonUpdated", TaxonAggregateType, taxon.id, TaxonPayload{TaxonID: taxon.id, SortOrder: sortOrder, Translations: clean})
	return nil
}

// Archive xóa mềm, ghi nhận TaxonArchived; đã xóa thì không làm gì (idempotent). Sản phẩm vẫn giữ liên kết, phía đọc
// công khai lọc bỏ.
func (taxon *Taxon) Archive(now time.Time) {
	if taxon.archivedAt != nil {
		return
	}
	taxon.archivedAt = &now
	taxon.record("TaxonArchived", TaxonAggregateType, taxon.id, ArchivedPayload{ID: taxon.id, ArchivedAt: now})
}

// ID trả định danh.
func (taxon *Taxon) ID() string { return taxon.id }

// Kind trả loại (TaxonKindCollection hoặc TaxonKindTag).
func (taxon *Taxon) Kind() string { return taxon.kind }

// SortOrder trả thứ tự hiển thị trong cùng loại (nhỏ trước).
func (taxon *Taxon) SortOrder() int32 { return taxon.sortOrder }

// ArchivedAt trả thời điểm xóa mềm; nil = đang hoạt động.
func (taxon *Taxon) ArchivedAt() *time.Time { return taxon.archivedAt }

// Version trả phiên bản đã lưu (optimistic concurrency); repository tăng khi cập nhật.
func (taxon *Taxon) Version() int64 { return taxon.version }

// Translations trả bản dịch hiện hành (bản sao), luôn có DefaultLocale.
func (taxon *Taxon) Translations() []Translation { return slices.Clone(taxon.translations) }

// SlugHistory trả slug đã thay (bản sao).
func (taxon *Taxon) SlugHistory() []SlugRedirect { return slices.Clone(taxon.slugHistory) }
