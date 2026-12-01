-- name: GetTaxonForUpdate :one
SELECT id, kind, sort_order, archived_at, version FROM taxon WHERE id = $1 FOR UPDATE;

-- name: ListTaxonTranslations :many
SELECT locale, name, description, slug FROM taxon_translation WHERE taxon_id = $1 ORDER BY locale;

-- name: ListTaxonSlugHistory :many
SELECT locale, slug, replaced_at FROM taxon_slug_history WHERE taxon_id = $1 ORDER BY replaced_at, locale, slug;

-- name: TaxonSlugTaken :one
-- Có khoá "locale slug" nào trong @keys đã được taxon khác (cả hai loại, kể cả đã xóa) dùng; slug và locale không chứa khoảng trắng (CHECK) nên khoá không nhập nhằng.
SELECT EXISTS (SELECT 1 FROM taxon_translation WHERE taxon_id <> @taxon_id AND locale || ' ' || slug = ANY(@keys::text[]));

-- name: InsertTaxon :exec
INSERT INTO taxon (id, kind, sort_order, archived_at, version) VALUES ($1, $2, $3, $4, $5);

-- name: UpdateTaxon :execrows
UPDATE taxon SET sort_order = $2, archived_at = $3, version = version + 1 WHERE id = $1 AND version = $4;

-- name: DeleteTaxonTranslations :exec
DELETE FROM taxon_translation WHERE taxon_id = $1;

-- name: InsertTaxonTranslation :exec
INSERT INTO taxon_translation (taxon_id, locale, name, description, slug) VALUES ($1, $2, $3, $4, $5);

-- name: DeleteTaxonSlugHistory :exec
DELETE FROM taxon_slug_history WHERE taxon_id = $1;

-- name: InsertTaxonSlugHistory :exec
INSERT INTO taxon_slug_history (taxon_id, locale, slug, replaced_at) VALUES ($1, $2, $3, $4);

-- name: ListAllTaxa :many
-- Mọi taxon của loại kèm bản dịch (jsonb, sắp theo locale) cho trang quản trị.
SELECT x.id, x.sort_order, (x.archived_at IS NOT NULL)::boolean AS archived, x.version,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', t.locale, 'name', t.name, 'description', t.description, 'slug', t.slug) ORDER BY t.locale)
                 FROM taxon_translation t WHERE t.taxon_id = x.id), '[]')::jsonb AS translations
FROM taxon x WHERE x.kind = $1;

-- name: ListActiveTaxonTexts :many
SELECT x.id, x.sort_order, t.locale, t.name, t.description, t.slug
FROM taxon x JOIN taxon_translation t ON t.taxon_id = x.id
WHERE x.kind = @kind AND x.archived_at IS NULL AND t.locale = ANY(@locales::text[]);
