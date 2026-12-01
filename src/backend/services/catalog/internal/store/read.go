package store

import (
	"context"
	"encoding/json"
	"fmt"

	"minibox/services/catalog/internal/app/query"
	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// Reader cài các port đọc của app/query bằng read query sqlc chiếu thẳng DTO, chạy trên pool ngoài transaction.
// Dùng chung an toàn giữa goroutine (pool đã an toàn).
type Reader struct {
	queries *db.Queries
}

// NewReader tạo Reader trên database (pool role catalog_app; *pgxpool.Pool thoả db.DBTX).
func NewReader(database db.DBTX) *Reader {
	return &Reader{queries: db.New(database)}
}

// LocaleReplicas cài query.LocaleReader.
func (reader *Reader) LocaleReplicas(ctx context.Context) (map[string]domain.LocaleReplica, error) {
	rows, err := reader.queries.ListLocaleReplicas(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: đọc bản sao locale: %w", err)
	}
	replicas := make(map[string]domain.LocaleReplica, len(rows))
	for _, row := range rows {
		replicas[row.Code] = domain.LocaleReplica{Enabled: row.Enabled, Fallback: valueOf(row.FallbackCode)}
	}
	return replicas, nil
}

// ListAllCategories cài query.CategoryReader.
func (reader *Reader) ListAllCategories(ctx context.Context) ([]query.CategoryAdminRow, error) {
	rows, err := reader.queries.ListAllCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: đọc danh mục: %w", err)
	}
	result := make([]query.CategoryAdminRow, 0, len(rows))
	for _, row := range rows {
		var translations []domain.Translation
		if err := json.Unmarshal(row.Translations, &translations); err != nil {
			return nil, fmt.Errorf("store: giải bản dịch danh mục: %w", err)
		}
		result = append(result, query.CategoryAdminRow{ID: row.ID, ParentID: valueOf(row.ParentID), SortOrder: row.SortOrder,
			Archived: row.Archived, Version: row.Version, Translations: translations})
	}
	return result, nil
}

// ListActiveCategoryTexts cài query.CategoryReader.
func (reader *Reader) ListActiveCategoryTexts(ctx context.Context, locales []string) ([]query.CategoryTextRow, error) {
	rows, err := reader.queries.ListActiveCategoryTexts(ctx, locales)
	if err != nil {
		return nil, fmt.Errorf("store: đọc bản dịch danh mục: %w", err)
	}
	result := make([]query.CategoryTextRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, query.CategoryTextRow{ID: row.ID, ParentID: valueOf(row.ParentID), SortOrder: row.SortOrder,
			Text: domain.Translation{Locale: row.Locale, Name: row.Name, Description: valueOf(row.Description), Slug: row.Slug}})
	}
	return result, nil
}

// ListAllTaxa cài query.TaxonReader.
func (reader *Reader) ListAllTaxa(ctx context.Context, kind string) ([]query.TaxonAdminRow, error) {
	rows, err := reader.queries.ListAllTaxa(ctx, kind)
	if err != nil {
		return nil, fmt.Errorf("store: đọc taxon: %w", err)
	}
	result := make([]query.TaxonAdminRow, 0, len(rows))
	for _, row := range rows {
		var translations []domain.Translation
		if err := json.Unmarshal(row.Translations, &translations); err != nil {
			return nil, fmt.Errorf("store: giải bản dịch taxon: %w", err)
		}
		result = append(result, query.TaxonAdminRow{ID: row.ID, SortOrder: row.SortOrder, Archived: row.Archived, Version: row.Version,
			Translations: translations})
	}
	return result, nil
}

// ListActiveTaxonTexts cài query.TaxonReader.
func (reader *Reader) ListActiveTaxonTexts(ctx context.Context, kind string, locales []string) ([]query.TaxonTextRow, error) {
	rows, err := reader.queries.ListActiveTaxonTexts(ctx, db.ListActiveTaxonTextsParams{Kind: kind, Locales: locales})
	if err != nil {
		return nil, fmt.Errorf("store: đọc bản dịch taxon: %w", err)
	}
	result := make([]query.TaxonTextRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, query.TaxonTextRow{ID: row.ID, SortOrder: row.SortOrder,
			Text: domain.Translation{Locale: row.Locale, Name: row.Name, Description: valueOf(row.Description), Slug: row.Slug}})
	}
	return result, nil
}

// ListAllProductTypes cài query.ProductTypeReader.
func (reader *Reader) ListAllProductTypes(ctx context.Context) ([]query.ProductTypeAdminRow, error) {
	rows, err := reader.queries.ListAllProductTypes(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: đọc nhóm sản phẩm: %w", err)
	}
	result := make([]query.ProductTypeAdminRow, 0, len(rows))
	for _, row := range rows {
		names, warnings, attributes, err := productTypeDocuments(row.Names, row.Warnings, row.Attributes)
		if err != nil {
			return nil, err
		}
		result = append(result, query.ProductTypeAdminRow{ID: row.ID, Code: row.Code, SortOrder: row.SortOrder, Archived: row.ArchivedAt != nil,
			Version: row.Version, Names: names, Attributes: attributes, RequiresSafetyInfo: row.RequiresSafetyInfo, Warnings: warnings})
	}
	return result, nil
}
