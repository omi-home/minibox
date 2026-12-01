package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// CategoryRepository cài app.CategoryRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type CategoryRepository struct{}

// LockTree lấy pg_advisory_xact_lock của cây danh mục rồi đọc vị trí của mọi danh mục.
func (CategoryRepository) LockTree(ctx context.Context) ([]app.CategoryNode, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	if err := queries.LockCategoryTree(ctx); err != nil {
		return nil, fmt.Errorf("store: khoá cây danh mục: %w", err)
	}
	rows, err := queries.ListCategoryNodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: đọc cây danh mục: %w", err)
	}
	nodes := make([]app.CategoryNode, 0, len(rows))
	for _, row := range rows {
		nodes = append(nodes, app.CategoryNode{ID: row.ID, ParentID: valueOf(row.ParentID), Archived: row.Archived})
	}
	return nodes, nil
}

// GetForUpdate tải danh mục bằng SELECT … FOR UPDATE kèm bản dịch và lịch sử slug; không có → domain.ErrCategoryNotFound.
func (CategoryRepository) GetForUpdate(ctx context.Context, id string) (*domain.Category, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetCategoryForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrCategoryNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải danh mục: %w", err)
	}
	translationRows, err := queries.ListCategoryTranslations(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("store: tải bản dịch danh mục: %w", err)
	}
	historyRows, err := queries.ListCategorySlugHistory(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("store: tải lịch sử slug danh mục: %w", err)
	}
	translations := make([]domain.Translation, 0, len(translationRows))
	for _, text := range translationRows {
		translations = append(translations, domain.Translation{Locale: text.Locale, Name: text.Name, Description: valueOf(text.Description), Slug: text.Slug})
	}
	history := make([]domain.SlugRedirect, 0, len(historyRows))
	for _, redirect := range historyRows {
		history = append(history, domain.SlugRedirect{Locale: redirect.Locale, Slug: redirect.Slug, ReplacedAt: redirect.ReplacedAt})
	}
	return domain.RestoreCategory(row.ID, valueOf(row.ParentID), row.SortOrder, row.ArchivedAt, row.Version, translations, history), nil
}

// AnySlugTaken báo có (locale, slug) nào trong texts đã được danh mục khác dùng.
// ponytail: kiểm trước khi ghi; hai lệnh song song cùng slug vẫn có thể lọt và vỡ unique index category_translation_slug (500).
func (CategoryRepository) AnySlugTaken(ctx context.Context, categoryID string, texts []domain.Translation) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	taken, err := queries.CategorySlugTaken(ctx, db.CategorySlugTakenParams{CategoryID: categoryID, Keys: slugKeys(texts)})
	if err != nil {
		return false, fmt.Errorf("store: kiểm slug danh mục: %w", err)
	}
	return taken, nil
}

// Add chèn danh mục mới kèm bản dịch.
func (CategoryRepository) Add(ctx context.Context, category *domain.Category) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertCategory(ctx, db.InsertCategoryParams{ID: category.ID(), ParentID: nullable(category.ParentID()),
		SortOrder: category.SortOrder(), ArchivedAt: category.ArchivedAt(), Version: category.Version()}); err != nil {
		return fmt.Errorf("store: thêm danh mục: %w", err)
	}
	return writeCategoryChildren(ctx, queries, category)
}

// Update lưu danh mục khi version trong DB vẫn bằng category.Version() (tăng version), ghi lại bản dịch và lịch sử slug;
// lệch → domain.ErrVersionConflict.
func (CategoryRepository) Update(ctx context.Context, category *domain.Category) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateCategory(ctx, db.UpdateCategoryParams{ID: category.ID(), ParentID: nullable(category.ParentID()),
		SortOrder: category.SortOrder(), ArchivedAt: category.ArchivedAt(), Version: category.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật danh mục: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	if err := queries.DeleteCategoryTranslations(ctx, category.ID()); err != nil {
		return fmt.Errorf("store: xoá bản dịch danh mục: %w", err)
	}
	if err := queries.DeleteCategorySlugHistory(ctx, category.ID()); err != nil {
		return fmt.Errorf("store: xoá lịch sử slug danh mục: %w", err)
	}
	return writeCategoryChildren(ctx, queries, category)
}

// writeCategoryChildren chèn bản dịch và lịch sử slug hiện hành của danh mục (đã xoá bản cũ nếu là cập nhật).
func writeCategoryChildren(ctx context.Context, queries *db.Queries, category *domain.Category) error {
	for _, text := range category.Translations() {
		if err := queries.InsertCategoryTranslation(ctx, db.InsertCategoryTranslationParams{CategoryID: category.ID(), Locale: text.Locale,
			Name: text.Name, Description: nullable(text.Description), Slug: text.Slug}); err != nil {
			return writeError(err, "category_translation_slug", domain.ErrCategorySlugTaken, "ghi bản dịch danh mục")
		}
	}
	for _, redirect := range category.SlugHistory() {
		if err := queries.InsertCategorySlugHistory(ctx, db.InsertCategorySlugHistoryParams{CategoryID: category.ID(), Locale: redirect.Locale,
			Slug: redirect.Slug, ReplacedAt: redirect.ReplacedAt}); err != nil {
			return fmt.Errorf("store: ghi lịch sử slug danh mục: %w", err)
		}
	}
	return nil
}
