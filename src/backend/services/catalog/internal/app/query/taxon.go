package query

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// TaxonTextRow là một bản dịch (thuộc chuỗi fallback) của bộ sưu tập/thẻ đang hoạt động.
type TaxonTextRow struct {
	ID        string
	SortOrder int32
	Text      domain.Translation
}

// TaxonAdminRow là bộ sưu tập/thẻ kèm mọi bản dịch (sắp theo locale) cho trang quản trị.
type TaxonAdminRow struct {
	ID           string
	SortOrder    int32
	Archived     bool
	Version      int64
	Translations []domain.Translation
}

// TaxonReader đọc bộ sưu tập/thẻ cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type TaxonReader interface {
	LocaleReader
	// ListAllTaxa trả mọi taxon thuộc kind (kể cả đã xóa) kèm mọi bản dịch.
	ListAllTaxa(ctx context.Context, kind string) ([]TaxonAdminRow, error)
	// ListActiveTaxonTexts trả bản dịch thuộc locales của taxon đang hoạt động thuộc kind (nhiều dòng mỗi taxon).
	ListActiveTaxonTexts(ctx context.Context, kind string, locales []string) ([]TaxonTextRow, error)
}

// TaxonView là bộ sưu tập/thẻ công khai; Text.Locale khác locale yêu cầu là bản fallback.
type TaxonView struct {
	ID   string
	Text domain.Translation
}

// Taxa đọc bộ sưu tập/thẻ.
type Taxa struct {
	reader TaxonReader
}

// NewTaxa ghép handler từ port đọc (gọi ở cmd/catalog).
func NewTaxa(reader TaxonReader) *Taxa {
	return &Taxa{reader: reader}
}

// Public trả taxon đang hoạt động thuộc kind theo locale (công khai), mỗi taxon một bản dịch tốt nhất theo chuỗi fallback,
// sắp theo thứ tự rồi tên. Lỗi: domain.ErrTaxonKindInvalid; domain.ErrValidationFailed nếu locale sai dạng.
func (handler *Taxa) Public(ctx context.Context, kind, locale string) ([]TaxonView, error) {
	if !domain.IsValidTaxonKind(kind) {
		return nil, domain.ErrTaxonKindInvalid
	}
	chain, err := localeChain(ctx, handler.reader, locale)
	if err != nil {
		return nil, err
	}
	rows, err := handler.reader.ListActiveTaxonTexts(ctx, kind, chain)
	if err != nil {
		return nil, err
	}
	best := slices.Collect(maps.Values(domain.PickPerKey(rows, func(row TaxonTextRow) string { return row.ID },
		func(row TaxonTextRow) string { return row.Text.Locale }, chain)))
	slices.SortFunc(best, func(left, right TaxonTextRow) int {
		return cmp.Or(cmp.Compare(left.SortOrder, right.SortOrder), cmp.Compare(left.Text.Name, right.Text.Name), cmp.Compare(left.ID, right.ID))
	})
	views := make([]TaxonView, 0, len(best))
	for _, row := range best {
		views = append(views, TaxonView{ID: row.ID, Text: row.Text})
	}
	return views, nil
}

// Admin trả mọi taxon thuộc kind (kể cả đã xóa, mọi bản dịch), sắp theo thứ tự rồi tên vi.
// Lỗi: domain.ErrTaxonKindInvalid; authz.ErrForbidden nếu thiếu app.PermissionCollectionManage.
func (handler *Taxa) Admin(ctx context.Context, kind string) ([]TaxonAdminRow, error) {
	if !domain.IsValidTaxonKind(kind) {
		return nil, domain.ErrTaxonKindInvalid
	}
	if err := authz.Ensure(ctx, app.PermissionCollectionManage, ""); err != nil {
		return nil, err
	}
	rows, err := handler.reader.ListAllTaxa(ctx, kind)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(left, right TaxonAdminRow) int {
		return cmp.Or(cmp.Compare(left.SortOrder, right.SortOrder), cmp.Compare(defaultName(left.Translations), defaultName(right.Translations)))
	})
	return rows, nil
}
