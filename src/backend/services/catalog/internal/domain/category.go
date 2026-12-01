package domain

import (
	"slices"
	"time"
)

// CategoryAggregateType là AggregateType của mọi event của Category.
const CategoryAggregateType = "Category"

var categoryTranslationErrors = translationErrors{invalid: ErrCategoryTranslationInvalid, defaultMissing: ErrCategoryDefaultTranslationMissing}

// Category là danh mục sản phẩm nhiều cấp (bảng category, BR-CAT-01): cây cha–con không vòng, tên/mô tả/slug theo locale
// (category_translation), slug cũ lưu ở category_slug_history để redirect 301. Kết thúc bằng xóa mềm, slug của danh mục đã
// xóa vẫn giữ chỗ. Cha tồn tại và chưa xóa cần đọc danh mục khác: app kiểm dưới khoá cây.
type Category struct {
	id         string
	parentID   string
	sortOrder  int32
	archivedAt *time.Time
	version    int64
	pages
	events
}

// CategoryPayload là payload audit của CategoryCreated/CategoryUpdated.
type CategoryPayload struct {
	CategoryID   string        `json:"categoryId"`
	ParentID     string        `json:"parentId,omitempty"`
	SortOrder    int32         `json:"sortOrder"`
	Translations []Translation `json:"translations"`
}

// CategoryMovedPayload là payload audit của CategoryMoved; ParentID rỗng = lên gốc.
type CategoryMovedPayload struct {
	CategoryID string    `json:"categoryId"`
	ParentID   string    `json:"parentId,omitempty"`
	MovedAt    time.Time `json:"movedAt"`
}

// ArchivedPayload là payload audit của sự kiện xóa mềm (CategoryArchived, TaxonArchived, ProductTypeArchived).
type ArchivedPayload struct {
	ID         string    `json:"id"`
	ArchivedAt time.Time `json:"archivedAt"`
}

// NewCategory tạo danh mục id (UUIDv7 do app sinh) dưới parentID (rỗng = gốc), ghi nhận CategoryCreated.
// Lỗi: ErrCategoryTranslationInvalid, ErrCategoryDefaultTranslationMissing.
func NewCategory(id, parentID string, sortOrder int32, texts []Translation, now time.Time) (*Category, error) {
	clean, err := cleanTranslations(texts, categoryTranslationErrors)
	if err != nil {
		return nil, err
	}
	category := &Category{id: id, parentID: parentID, sortOrder: sortOrder, pages: pages{translations: clean}}
	category.record("CategoryCreated", CategoryAggregateType, id, CategoryPayload{CategoryID: id, ParentID: parentID, SortOrder: sortOrder, Translations: clean})
	return category, nil
}

// RestoreCategory dựng lại danh mục đã lưu; chỉ repository ở tầng store dùng, không kiểm lại bất biến.
func RestoreCategory(id, parentID string, sortOrder int32, archivedAt *time.Time, version int64, translations []Translation, slugHistory []SlugRedirect) *Category {
	return &Category{id: id, parentID: parentID, sortOrder: sortOrder, archivedAt: archivedAt, version: version,
		pages: pages{translations: translations, slugHistory: slugHistory}}
}

// Update thay thứ tự và toàn bộ bản dịch (slug đổi hoặc locale bị bỏ thì slug cũ vào lịch sử), ghi nhận CategoryUpdated.
// Lỗi (danh mục giữ nguyên): ErrCategoryArchived, ErrCategoryTranslationInvalid, ErrCategoryDefaultTranslationMissing.
func (category *Category) Update(sortOrder int32, texts []Translation, now time.Time) error {
	if category.archivedAt != nil {
		return ErrCategoryArchived
	}
	clean, err := cleanTranslations(texts, categoryTranslationErrors)
	if err != nil {
		return err
	}
	category.replace(clean, now)
	category.sortOrder = sortOrder
	category.record("CategoryUpdated", CategoryAggregateType, category.id, CategoryPayload{CategoryID: category.id, ParentID: category.parentID, SortOrder: sortOrder, Translations: clean})
	return nil
}

// MoveTo chuyển danh mục sang parentID (rỗng = gốc), ghi nhận CategoryMoved. parents là id → cha hiện tại (rỗng = gốc) của
// mọi danh mục, đọc dưới khoá cây. Lỗi: ErrCategoryArchived; ErrCategoryCycle nếu cha mới là chính nó hoặc con/cháu của nó
// (kể cả khi dữ liệu sẵn có vòng: số bước bị giới hạn).
func (category *Category) MoveTo(parentID string, parents map[string]string, now time.Time) error {
	if category.archivedAt != nil {
		return ErrCategoryArchived
	}
	steps := 0
	for current := parentID; current != ""; current = parents[current] {
		steps++
		if current == category.id || steps > len(parents)+1 {
			return ErrCategoryCycle
		}
	}
	category.parentID = parentID
	category.record("CategoryMoved", CategoryAggregateType, category.id, CategoryMovedPayload{CategoryID: category.id, ParentID: parentID, MovedAt: now})
	return nil
}

// Archive xóa mềm danh mục, ghi nhận CategoryArchived; đã xóa thì không làm gì (idempotent). hasActiveChildren đọc dưới
// khoá cây. Lỗi: ErrCategoryHasActiveChildren.
func (category *Category) Archive(hasActiveChildren bool, now time.Time) error {
	if category.archivedAt != nil {
		return nil
	}
	if hasActiveChildren {
		return ErrCategoryHasActiveChildren
	}
	category.archivedAt = &now
	category.record("CategoryArchived", CategoryAggregateType, category.id, ArchivedPayload{ID: category.id, ArchivedAt: now})
	return nil
}

// ID trả định danh.
func (category *Category) ID() string { return category.id }

// ParentID trả danh mục cha; rỗng = gốc.
func (category *Category) ParentID() string { return category.parentID }

// SortOrder trả thứ tự trong cùng cha (nhỏ trước).
func (category *Category) SortOrder() int32 { return category.sortOrder }

// ArchivedAt trả thời điểm xóa mềm; nil = đang hoạt động.
func (category *Category) ArchivedAt() *time.Time { return category.archivedAt }

// Version trả phiên bản đã lưu (optimistic concurrency); repository tăng khi cập nhật.
func (category *Category) Version() int64 { return category.version }

// Translations trả bản dịch hiện hành (bản sao), luôn có DefaultLocale.
func (category *Category) Translations() []Translation { return slices.Clone(category.translations) }

// SlugHistory trả slug đã thay (bản sao).
func (category *Category) SlugHistory() []SlugRedirect { return slices.Clone(category.slugHistory) }
