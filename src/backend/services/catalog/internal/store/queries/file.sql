-- Upload qua quarantine và file số (#623).

-- name: GetFileUpload :one
SELECT id, purpose, file_name, content_type, kind, declared_size, status, reject_reason, sha256, created_by, created_at, updated_at, version
FROM file_upload WHERE id = $1;

-- name: GetFileUploadForUpdate :one
SELECT id, purpose, file_name, content_type, kind, declared_size, status, reject_reason, sha256, created_by, created_at, updated_at, version
FROM file_upload WHERE id = $1 FOR UPDATE;

-- name: NextScanningUpload :one
-- Upload chờ kiểm cũ nhất ngoài @skip; dòng đang bị worker khác khoá thì bỏ qua.
SELECT id, purpose, file_name, content_type, kind, declared_size, status, reject_reason, sha256, created_by, created_at, updated_at, version
FROM file_upload
WHERE status = 'scanning' AND NOT (id = ANY(@skip::uuid[]))
ORDER BY updated_at, id
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- name: InsertFileUpload :exec
INSERT INTO file_upload (id, purpose, file_name, content_type, kind, declared_size, status, reject_reason, sha256, created_by, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: UpdateFileUpload :execrows
UPDATE file_upload SET status = @status, reject_reason = @reject_reason, sha256 = @sha256, updated_at = @updated_at, version = version + 1
WHERE id = @id AND version = @version;

-- name: GetDigitalFileForUpdate :one
SELECT id, product_id, variant_id, name, created_at, version FROM digital_file WHERE id = $1 FOR UPDATE;

-- name: ListDigitalFilesByProduct :many
SELECT id, product_id, variant_id, name, created_at, version FROM digital_file WHERE product_id = $1 ORDER BY created_at, id;

-- name: ListFileVersions :many
SELECT file_id, number, upload_id, sha256, size, kind, file_name, created_by, created_at
FROM file_version WHERE file_id = ANY(@file_ids::uuid[]) ORDER BY file_id, number;

-- name: ListFileSources :many
SELECT file_id, kind, owner, source_url, license, evidence_upload_id, valid_until, scope, attribution, print_for_sale, distribute_file,
       grant_buyer_print_for_sale, share_alike
FROM file_source WHERE file_id = ANY(@file_ids::uuid[]);

-- name: ListFileSaleLicenses :many
SELECT file_id, kind, forbid_redistribution, include_attribution FROM file_sale_license WHERE file_id = ANY(@file_ids::uuid[]);

-- name: FileUploadUsed :one
SELECT EXISTS (SELECT 1 FROM file_version WHERE upload_id = $1);

-- name: InsertDigitalFile :exec
INSERT INTO digital_file (id, product_id, variant_id, name, created_at) VALUES ($1, $2, $3, $4, $5);

-- name: InsertFileVersion :exec
-- Phiên bản chỉ ghi thêm: phiên bản đã lưu (cùng file_id, number) giữ nguyên.
INSERT INTO file_version (id, file_id, number, upload_id, sha256, size, kind, file_name, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (file_id, number) DO NOTHING;

-- name: BumpDigitalFileVersion :execrows
UPDATE digital_file SET version = version + 1 WHERE id = @id AND version = @version;

-- name: UpsertFileSource :exec
INSERT INTO file_source (file_id, kind, owner, source_url, license, evidence_upload_id, valid_until, scope, attribution, print_for_sale,
                         distribute_file, grant_buyer_print_for_sale, share_alike)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (file_id) DO UPDATE SET kind = EXCLUDED.kind, owner = EXCLUDED.owner, source_url = EXCLUDED.source_url, license = EXCLUDED.license,
  evidence_upload_id = EXCLUDED.evidence_upload_id, valid_until = EXCLUDED.valid_until, scope = EXCLUDED.scope, attribution = EXCLUDED.attribution,
  print_for_sale = EXCLUDED.print_for_sale, distribute_file = EXCLUDED.distribute_file,
  grant_buyer_print_for_sale = EXCLUDED.grant_buyer_print_for_sale, share_alike = EXCLUDED.share_alike;

-- name: UpsertFileSaleLicense :exec
INSERT INTO file_sale_license (file_id, kind, forbid_redistribution, include_attribution) VALUES ($1, $2, $3, $4)
ON CONFLICT (file_id) DO UPDATE SET kind = EXCLUDED.kind, forbid_redistribution = EXCLUDED.forbid_redistribution,
  include_attribution = EXCLUDED.include_attribution;

-- name: DeleteFileSaleLicense :exec
DELETE FROM file_sale_license WHERE file_id = $1;

-- Bộ media của sản phẩm.

-- name: GetGalleryForUpdate :one
SELECT version FROM product_gallery WHERE product_id = $1 FOR UPDATE;

-- name: GetGalleryVersion :one
SELECT version FROM product_gallery WHERE product_id = $1;

-- name: ProductExists :one
SELECT EXISTS (SELECT 1 FROM product WHERE id = $1);

-- name: ListProductMedia :many
SELECT m.media_id, m.variant_id,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('locale', a.locale, 'text', a.text) ORDER BY a.locale)
                 FROM product_media_alt a WHERE a.media_row_id = m.id), '[]')::jsonb AS alt
FROM product_media m WHERE m.product_id = $1 ORDER BY m.position;

-- name: ListProductPreviews :many
SELECT sha256, variant_id FROM product_preview WHERE product_id = $1 ORDER BY position;

-- name: InsertGallery :exec
INSERT INTO product_gallery (product_id) VALUES ($1);

-- name: BumpGalleryVersion :execrows
UPDATE product_gallery SET version = version + 1 WHERE product_id = @product_id AND version = @version;

-- name: DeleteProductMedia :exec
DELETE FROM product_media WHERE product_id = $1;

-- name: InsertProductMedia :exec
INSERT INTO product_media (id, product_id, variant_id, media_id, position) VALUES ($1, $2, $3, $4, $5);

-- name: InsertProductMediaAlt :exec
INSERT INTO product_media_alt (media_row_id, locale, text) VALUES ($1, $2, $3);

-- name: DeleteProductPreviews :exec
DELETE FROM product_preview WHERE product_id = $1;

-- name: InsertProductPreview :exec
INSERT INTO product_preview (id, product_id, variant_id, sha256, position) VALUES ($1, $2, $3, $4, $5);
