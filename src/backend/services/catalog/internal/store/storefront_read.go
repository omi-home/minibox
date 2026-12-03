package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"minibox/pkg/outbox"
	"minibox/services/catalog/internal/app/query"
	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// PublishedProductBySlug cài query.StorefrontReader.
func (reader *Reader) PublishedProductBySlug(ctx context.Context, slug string, locales []string) (string, bool, error) {
	id, err := reader.queries.FindPublishedProductBySlug(ctx, db.FindPublishedProductBySlugParams{Slug: slug, Locales: locales})
	ok, err := found(err, "tìm sản phẩm theo slug")
	return id, ok, err
}

// IsProductPublished cài query.StorefrontReader.
func (reader *Reader) IsProductPublished(ctx context.Context, id string) (bool, error) {
	published, err := reader.queries.IsProductPublished(ctx, id)
	if err != nil {
		return false, fmt.Errorf("store: đọc trạng thái sản phẩm: %w", err)
	}
	return published, nil
}

// RedirectSlugs cài query.StorefrontReader.
func (reader *Reader) RedirectSlugs(ctx context.Context, kind, slug string, locales []string) ([]query.LocaleSlug, error) {
	rows, err := reader.queries.ListRedirectSlugs(ctx, db.ListRedirectSlugsParams{Kind: kind, Slug: slug, Locales: locales})
	if err != nil {
		return nil, fmt.Errorf("store: đọc lịch sử slug: %w", err)
	}
	slugs := make([]query.LocaleSlug, 0, len(rows))
	for _, row := range rows {
		slugs = append(slugs, query.LocaleSlug{Locale: row.Locale, Slug: row.Slug})
	}
	return slugs, nil
}

// PublicSlugs cài query.StorefrontReader: slug hiện hành mọi locale của đối tượng công khai loại kind.
func (reader *Reader) PublicSlugs(ctx context.Context, kind string) ([]query.PublicSlug, error) {
	rows, err := reader.queries.ListPublicSlugs(ctx, kind)
	if err != nil {
		return nil, fmt.Errorf("store: đọc slug công khai: %w", err)
	}
	slugs := make([]query.PublicSlug, 0, len(rows))
	for _, row := range rows {
		slugs = append(slugs, query.PublicSlug{ID: row.ID, Locale: row.Locale, Slug: row.Slug})
	}
	return slugs, nil
}

// Search cài query.StorefrontReader bằng một câu SQL (lọc, sắp xếp, facet) trên search_document.
func (reader *Reader) Search(ctx context.Context, criteria query.SearchCriteria) (query.SearchResult, error) {
	row, err := reader.queries.SearchCatalog(ctx, db.SearchCatalogParams{RowLimit: criteria.Limit, Text: criteria.Text, Locale: criteria.Locale,
		CategoryID: optional(criteria.CategoryID), TaxonID: optional(criteria.TaxonID), MinPrice: criteria.MinPrice, MaxPrice: criteria.MaxPrice, AttributeID: optional(criteria.AttributeID),
		AttributeValue: optional(criteria.AttributeValue), InStock: &criteria.InStock, NeedsPrint: &criteria.NeedsPrint, HasFile: &criteria.HasFile,
		Sort: criteria.Sort})
	if err != nil {
		return query.SearchResult{}, fmt.Errorf("store: tìm kiếm: %w", err)
	}
	result := query.SearchResult{Flags: query.FlagFacets{InStock: row.InStock, NeedsPrint: row.NeedsPrint, HasFile: row.HasFile}}
	if err := errors.Join(json.Unmarshal(row.Hits, &result.Hits), json.Unmarshal(row.Categories, &result.Categories),
		json.Unmarshal(row.Attributes, &result.Attributes)); err != nil {
		return query.SearchResult{}, fmt.Errorf("store: giải kết quả tìm kiếm: %w", err)
	}
	return result, nil
}

// optional đổi chuỗi rỗng thành nil cho tham số nullable.
func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// OutboxPublisher cài app.EventPublisher bằng outbox.Add: sự kiện ghi cùng transaction của uow.Do, relay gửi sau commit.
type OutboxPublisher struct{}

// Publish ghi event vào outbox; ngoài uow.Do trả outbox.ErrNoTransaction.
func (OutboxPublisher) Publish(ctx context.Context, messageType string, event any) error {
	return outbox.Add(ctx, messageType, event)
}

// LocaleReplicaRepository cài app.LocaleReplicaWriter trên transaction của uow.Do.
type LocaleReplicaRepository struct{}

// Upsert ghi đè bản sao theo Code (INSERT … ON CONFLICT nên hai sự kiện song song cùng locale không đụng khoá chính).
func (LocaleReplicaRepository) Upsert(ctx context.Context, replica domain.LocaleReplicaRecord) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.UpsertLocaleReplica(ctx, db.UpsertLocaleReplicaParams{Code: replica.Code, Name: replica.Name, Enabled: replica.Enabled,
		SortOrder: replica.SortOrder, FallbackCode: optional(replica.Fallback)}); err != nil {
		return fmt.Errorf("store: ghi bản sao locale: %w", err)
	}
	return nil
}
