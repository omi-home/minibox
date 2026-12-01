package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// TaxonRepository cài app.TaxonRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type TaxonRepository struct{}

// GetForUpdate tải taxon bằng SELECT … FOR UPDATE kèm bản dịch và lịch sử slug; không có → domain.ErrTaxonNotFound.
func (TaxonRepository) GetForUpdate(ctx context.Context, id string) (*domain.Taxon, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetTaxonForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrTaxonNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải taxon: %w", err)
	}
	translationRows, err := queries.ListTaxonTranslations(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("store: tải bản dịch taxon: %w", err)
	}
	historyRows, err := queries.ListTaxonSlugHistory(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("store: tải lịch sử slug taxon: %w", err)
	}
	translations := make([]domain.Translation, 0, len(translationRows))
	for _, text := range translationRows {
		translations = append(translations, domain.Translation{Locale: text.Locale, Name: text.Name, Description: valueOf(text.Description), Slug: text.Slug})
	}
	history := make([]domain.SlugRedirect, 0, len(historyRows))
	for _, redirect := range historyRows {
		history = append(history, domain.SlugRedirect{Locale: redirect.Locale, Slug: redirect.Slug, ReplacedAt: redirect.ReplacedAt})
	}
	return domain.RestoreTaxon(row.ID, row.Kind, row.SortOrder, row.ArchivedAt, row.Version, translations, history), nil
}

// AnySlugTaken báo có (locale, slug) nào trong texts đã được taxon khác (cả hai loại) dùng.
// ponytail: kiểm trước khi ghi; hai lệnh song song cùng slug vẫn có thể vỡ unique index taxon_translation_slug (500).
func (TaxonRepository) AnySlugTaken(ctx context.Context, taxonID string, texts []domain.Translation) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	taken, err := queries.TaxonSlugTaken(ctx, db.TaxonSlugTakenParams{TaxonID: taxonID, Keys: slugKeys(texts)})
	if err != nil {
		return false, fmt.Errorf("store: kiểm slug taxon: %w", err)
	}
	return taken, nil
}

// Add chèn taxon mới kèm bản dịch.
func (TaxonRepository) Add(ctx context.Context, taxon *domain.Taxon) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertTaxon(ctx, db.InsertTaxonParams{ID: taxon.ID(), Kind: taxon.Kind(), SortOrder: taxon.SortOrder(),
		ArchivedAt: taxon.ArchivedAt(), Version: taxon.Version()}); err != nil {
		return fmt.Errorf("store: thêm taxon: %w", err)
	}
	return writeTaxonChildren(ctx, queries, taxon)
}

// Update lưu taxon khi version trong DB vẫn bằng taxon.Version() (tăng version), ghi lại bản dịch và lịch sử slug;
// lệch → domain.ErrVersionConflict.
func (TaxonRepository) Update(ctx context.Context, taxon *domain.Taxon) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateTaxon(ctx, db.UpdateTaxonParams{ID: taxon.ID(), SortOrder: taxon.SortOrder(), ArchivedAt: taxon.ArchivedAt(),
		Version: taxon.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật taxon: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	if err := queries.DeleteTaxonTranslations(ctx, taxon.ID()); err != nil {
		return fmt.Errorf("store: xoá bản dịch taxon: %w", err)
	}
	if err := queries.DeleteTaxonSlugHistory(ctx, taxon.ID()); err != nil {
		return fmt.Errorf("store: xoá lịch sử slug taxon: %w", err)
	}
	return writeTaxonChildren(ctx, queries, taxon)
}

// writeTaxonChildren chèn bản dịch và lịch sử slug hiện hành của taxon (đã xoá bản cũ nếu là cập nhật).
func writeTaxonChildren(ctx context.Context, queries *db.Queries, taxon *domain.Taxon) error {
	for _, text := range taxon.Translations() {
		if err := queries.InsertTaxonTranslation(ctx, db.InsertTaxonTranslationParams{TaxonID: taxon.ID(), Locale: text.Locale,
			Name: text.Name, Description: nullable(text.Description), Slug: text.Slug}); err != nil {
			return writeError(err, "taxon_translation_slug", domain.ErrTaxonSlugTaken, "ghi bản dịch taxon")
		}
	}
	for _, redirect := range taxon.SlugHistory() {
		if err := queries.InsertTaxonSlugHistory(ctx, db.InsertTaxonSlugHistoryParams{TaxonID: taxon.ID(), Locale: redirect.Locale,
			Slug: redirect.Slug, ReplacedAt: redirect.ReplacedAt}); err != nil {
			return fmt.Errorf("store: ghi lịch sử slug taxon: %w", err)
		}
	}
	return nil
}

// CountActive cài app.TaxonRepository: đếm taxon đang hoạt động thuộc kind trong ids.
func (TaxonRepository) CountActive(ctx context.Context, kind string, ids []string) (int, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return 0, err
	}
	count, err := queries.CountActiveTaxa(ctx, db.CountActiveTaxaParams{Kind: kind, Ids: ids})
	if err != nil {
		return 0, fmt.Errorf("store: đếm taxon: %w", err)
	}
	return int(count), nil
}

// OfKind cài app.TaxonRepository: trả id trong ids là taxon thuộc kind.
func (TaxonRepository) OfKind(ctx context.Context, kind string, ids []string) ([]string, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	found, err := queries.TaxaOfKind(ctx, db.TaxaOfKindParams{Kind: kind, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("store: đọc loại taxon: %w", err)
	}
	return found, nil
}
