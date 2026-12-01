-- name: LockCategoryTree :exec
-- Khoá tuần tự mọi thay đổi cấu trúc cây tới hết transaction (cùng khoá với bản .NET để hai bản chạy song song vẫn loại trừ nhau).
SELECT pg_advisory_xact_lock(hashtext('catalog.category'));

-- name: ListCategoryNodes :many
SELECT id, parent_id, (archived_at IS NOT NULL)::boolean AS archived FROM category;

-- name: GetCategoryForUpdate :one
SELECT id, parent_id, sort_order, archived_at, version FROM category WHERE id = $1 FOR UPDATE;

-- name: ListCategoryTranslations :many
SELECT locale, name, description, slug FROM category_translation WHERE category_id = $1 ORDER BY locale;

-- name: ListCategorySlugHistory :many
SELECT locale, slug, replaced_at FROM category_slug_history WHERE category_id = $1 ORDER BY replaced_at, locale, slug;

-- name: CategorySlugTaken :one
-- Có khoá "locale slug" nào trong @keys đã được danh mục khác dùng; slug và locale không chứa khoảng trắng (CHECK) nên khoá không nhập nhằng.
SELECT EXISTS (SELECT 1 FROM category_translation WHERE category_id <> @category_id AND locale || ' ' || slug = ANY(@keys::text[]));

-- name: InsertCategory :exec
INSERT INTO category (id, parent_id, sort_order, archived_at, version) VALUES ($1, $2, $3, $4, $5);

-- name: UpdateCategory :execrows
UPDATE category SET parent_id = $2, sort_order = $3, archived_at = $4, version = version + 1 WHERE id = $1 AND version = $5;

-- name: DeleteCategoryTranslations :exec
DELETE FROM category_translation WHERE category_id = $1;

-- name: InsertCategoryTranslation :exec
INSERT INTO category_translation (category_id, locale, name, description, slug) VALUES ($1, $2, $3, $4, $5);

-- name: DeleteCategorySlugHistory :exec
DELETE FROM category_slug_history WHERE category_id = $1;

-- name: InsertCategorySlugHistory :exec
INSERT INTO category_slug_history (category_id, locale, slug, replaced_at) VALUES ($1, $2, $3, $4);

-- name: ListAllCategories :many
-- Mọi danh mục kèm bản dịch (jsonb, sắp theo locale) cho trang quản trị.
SELECT c.id, c.parent_id, c.sort_order, (c.archived_at IS NOT NULL)::boolean AS archived, c.version,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', t.locale, 'name', t.name, 'description', t.description, 'slug', t.slug) ORDER BY t.locale)
                 FROM category_translation t WHERE t.category_id = c.id), '[]')::jsonb AS translations
FROM category c;

-- name: ListActiveCategoryTexts :many
SELECT c.id, c.parent_id, c.sort_order, t.locale, t.name, t.description, t.slug
FROM category c JOIN category_translation t ON t.category_id = c.id
WHERE c.archived_at IS NULL AND t.locale = ANY(@locales::text[]);

-- name: ListLocaleReplicas :many
SELECT code, enabled, fallback_code FROM locale_replica;
