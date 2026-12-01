package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"minibox/services/catalog/internal/app/query"
	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// UploadRepository cài app.UploadRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type UploadRepository struct{}

// Get tải upload; không có → domain.ErrUploadNotFound.
func (UploadRepository) Get(ctx context.Context, id string) (*domain.FileUpload, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetFileUpload(ctx, id)
	return restoreUpload(db.GetFileUploadRow(row), err)
}

// GetForUpdate tải upload bằng SELECT … FOR UPDATE; không có → domain.ErrUploadNotFound.
func (UploadRepository) GetForUpdate(ctx context.Context, id string) (*domain.FileUpload, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetFileUploadForUpdate(ctx, id)
	return restoreUpload(db.GetFileUploadRow(row), err)
}

// NextScanning khoá upload chờ kiểm cũ nhất ngoài skip (FOR UPDATE SKIP LOCKED); nil nếu không còn.
func (UploadRepository) NextScanning(ctx context.Context, skip []string) (*domain.FileUpload, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	if skip == nil {
		skip = []string{}
	}
	row, err := queries.NextScanningUpload(ctx, skip)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return restoreUpload(db.GetFileUploadRow(row), err)
}

func restoreUpload(row db.GetFileUploadRow, err error) (*domain.FileUpload, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrUploadNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải upload: %w", err)
	}
	return domain.RestoreFileUpload(row.ID, row.Purpose, row.FileName, row.ContentType, row.Kind, row.DeclaredSize, row.Status, valueOf(row.RejectReason),
		valueOf(row.Sha256), row.CreatedBy, row.CreatedAt, row.UpdatedAt, row.Version), nil
}

// Add lưu upload mới.
func (UploadRepository) Add(ctx context.Context, upload *domain.FileUpload) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertFileUpload(ctx, db.InsertFileUploadParams{ID: upload.ID(), Purpose: upload.Purpose(), FileName: upload.FileName(),
		ContentType: upload.ContentType(), Kind: upload.Kind(), DeclaredSize: upload.DeclaredSize(), Status: upload.Status(),
		RejectReason: nullable(upload.RejectReason()), Sha256: nullable(upload.Sha256()), CreatedBy: upload.CreatedBy(), CreatedAt: upload.CreatedAt(),
		UpdatedAt: upload.UpdatedAt()}); err != nil {
		return fmt.Errorf("store: thêm upload: %w", err)
	}
	return nil
}

// Update lưu trạng thái/kết quả kiểm nếu version khớp; lệch → domain.ErrVersionConflict.
func (UploadRepository) Update(ctx context.Context, upload *domain.FileUpload) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateFileUpload(ctx, db.UpdateFileUploadParams{ID: upload.ID(), Status: upload.Status(), RejectReason: nullable(upload.RejectReason()),
		Sha256: nullable(upload.Sha256()), UpdatedAt: upload.UpdatedAt(), Version: upload.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật upload: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}

// DigitalFileRepository cài app.DigitalFileRepository bằng sqlc trên transaction của uow.Do. Dùng chung an toàn.
type DigitalFileRepository struct{}

// GetForUpdate tải file số bằng SELECT … FOR UPDATE kèm phiên bản, nguồn, giấy phép; không có → domain.ErrDigitalFileNotFound.
func (DigitalFileRepository) GetForUpdate(ctx context.Context, id string) (*domain.DigitalFile, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetDigitalFileForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrDigitalFileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải file số: %w", err)
	}
	files, err := restoreFiles(ctx, queries, []db.DigitalFile{row})
	if err != nil {
		return nil, err
	}
	return files[0], nil
}

// UploadUsed báo upload đã là nội dung của một phiên bản file.
func (DigitalFileRepository) UploadUsed(ctx context.Context, uploadID string) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	used, err := queries.FileUploadUsed(ctx, uploadID)
	if err != nil {
		return false, fmt.Errorf("store: kiểm upload đã dùng: %w", err)
	}
	return used, nil
}

// ListByProduct tải mọi file số của sản phẩm theo thứ tự tạo.
func (DigitalFileRepository) ListByProduct(ctx context.Context, productID string) ([]*domain.DigitalFile, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := queries.ListDigitalFilesByProduct(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("store: đọc file số: %w", err)
	}
	return restoreFiles(ctx, queries, rows)
}

func restoreFiles(ctx context.Context, queries *db.Queries, rows []db.DigitalFile) ([]*domain.DigitalFile, error) {
	parts, err := loadFileParts(ctx, queries, rows)
	if err != nil {
		return nil, err
	}
	files := make([]*domain.DigitalFile, 0, len(rows))
	for _, row := range rows {
		files = append(files, domain.RestoreDigitalFile(row.ID, row.ProductID, valueOf(row.VariantID), row.Name, row.CreatedAt, row.Version,
			parts.versions[row.ID], parts.sources[row.ID], parts.licenses[row.ID]))
	}
	return files, nil
}

// fileParts là bảng con của các file số theo id file.
type fileParts struct {
	versions map[string][]domain.FileVersion
	sources  map[string]*domain.FileSource
	licenses map[string]*domain.SaleLicense
}

func loadFileParts(ctx context.Context, queries *db.Queries, rows []db.DigitalFile) (fileParts, error) {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	parts := fileParts{versions: map[string][]domain.FileVersion{}, sources: map[string]*domain.FileSource{}, licenses: map[string]*domain.SaleLicense{}}
	versions, err := queries.ListFileVersions(ctx, ids)
	if err != nil {
		return fileParts{}, fmt.Errorf("store: đọc phiên bản file: %w", err)
	}
	for _, version := range versions {
		parts.versions[version.FileID] = append(parts.versions[version.FileID], domain.FileVersion{Number: version.Number, UploadID: version.UploadID,
			Sha256: version.Sha256, Size: version.Size, Kind: version.Kind, FileName: version.FileName, CreatedBy: version.CreatedBy, CreatedAt: version.CreatedAt})
	}
	sources, err := queries.ListFileSources(ctx, ids)
	if err != nil {
		return fileParts{}, fmt.Errorf("store: đọc hồ sơ nguồn: %w", err)
	}
	for _, source := range sources {
		var validUntil *time.Time
		if source.ValidUntil.Valid {
			validUntil = &source.ValidUntil.Time
		}
		parts.sources[source.FileID] = &domain.FileSource{Kind: source.Kind, Owner: valueOf(source.Owner), SourceURL: valueOf(source.SourceUrl),
			License: valueOf(source.License), EvidenceUploadID: valueOf(source.EvidenceUploadID), ValidUntil: validUntil, Scope: valueOf(source.Scope),
			Attribution: valueOf(source.Attribution), PrintForSale: source.PrintForSale, DistributeFile: source.DistributeFile,
			GrantBuyerPrintForSale: source.GrantBuyerPrintForSale, ShareAlike: source.ShareAlike}
	}
	licenses, err := queries.ListFileSaleLicenses(ctx, ids)
	if err != nil {
		return fileParts{}, fmt.Errorf("store: đọc giấy phép bán: %w", err)
	}
	for _, license := range licenses {
		parts.licenses[license.FileID] = &domain.SaleLicense{Kind: license.Kind, ForbidRedistribution: license.ForbidRedistribution,
			IncludeAttribution: license.IncludeAttribution}
	}
	return parts, nil
}

// Add lưu file số mới kèm phiên bản và hồ sơ (nếu có).
func (repository DigitalFileRepository) Add(ctx context.Context, file *domain.DigitalFile) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertDigitalFile(ctx, db.InsertDigitalFileParams{ID: file.ID(), ProductID: file.ProductID(), VariantID: nullable(file.VariantID()),
		Name: file.Name(), CreatedAt: file.CreatedAt()}); err != nil {
		return fmt.Errorf("store: thêm file số: %w", err)
	}
	return saveFileParts(ctx, queries, file)
}

// Update lưu phiên bản mới, hồ sơ nguồn và giấy phép nếu version khớp; lệch → domain.ErrVersionConflict.
func (DigitalFileRepository) Update(ctx context.Context, file *domain.DigitalFile) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.BumpDigitalFileVersion(ctx, db.BumpDigitalFileVersionParams{ID: file.ID(), Version: file.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật file số: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return saveFileParts(ctx, queries, file)
}

// saveFileParts ghi thêm phiên bản chưa lưu (bản đã lưu giữ nguyên) và thay hồ sơ nguồn/giấy phép.
func saveFileParts(ctx context.Context, queries *db.Queries, file *domain.DigitalFile) error {
	for _, version := range file.Versions() {
		err := queries.InsertFileVersion(ctx, db.InsertFileVersionParams{ID: uuid.Must(uuid.NewV7()).String(), FileID: file.ID(), Number: version.Number,
			UploadID: version.UploadID, Sha256: version.Sha256, Size: version.Size, Kind: version.Kind, FileName: version.FileName,
			CreatedBy: version.CreatedBy, CreatedAt: version.CreatedAt})
		if err := writeError(err, "file_version_upload_id_key", domain.ErrDigitalFileUploadAlreadyUsed, "thêm phiên bản file"); err != nil {
			return err
		}
	}
	if source := file.Source(); source != nil {
		validUntil := pgtype.Date{}
		if source.ValidUntil != nil {
			validUntil = pgtype.Date{Time: *source.ValidUntil, Valid: true}
		}
		if err := queries.UpsertFileSource(ctx, db.UpsertFileSourceParams{FileID: file.ID(), Kind: source.Kind, Owner: nullable(source.Owner),
			SourceUrl: nullable(source.SourceURL), License: nullable(source.License), EvidenceUploadID: nullable(source.EvidenceUploadID), ValidUntil: validUntil,
			Scope: nullable(source.Scope), Attribution: nullable(source.Attribution), PrintForSale: source.PrintForSale, DistributeFile: source.DistributeFile,
			GrantBuyerPrintForSale: source.GrantBuyerPrintForSale, ShareAlike: source.ShareAlike}); err != nil {
			return fmt.Errorf("store: lưu hồ sơ nguồn: %w", err)
		}
	}
	license := file.License()
	if license == nil {
		if err := queries.DeleteFileSaleLicense(ctx, file.ID()); err != nil {
			return fmt.Errorf("store: gỡ giấy phép bán: %w", err)
		}
		return nil
	}
	if err := queries.UpsertFileSaleLicense(ctx, db.UpsertFileSaleLicenseParams{FileID: file.ID(), Kind: license.Kind,
		ForbidRedistribution: license.ForbidRedistribution, IncludeAttribution: license.IncludeAttribution}); err != nil {
		return fmt.Errorf("store: lưu giấy phép bán: %w", err)
	}
	return nil
}

// GalleryRepository cài app.GalleryRepository bằng sqlc trên transaction của uow.Do. Dùng chung an toàn.
type GalleryRepository struct{}

// GetForUpdate tải và khoá bộ media của sản phẩm; found = false nếu chưa có.
func (GalleryRepository) GetForUpdate(ctx context.Context, productID string) (*domain.ProductGallery, bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, false, err
	}
	version, err := queries.GetGalleryForUpdate(ctx, productID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("store: tải bộ media: %w", err)
	}
	media, previews, err := loadGallery(ctx, queries, productID)
	if err != nil {
		return nil, false, err
	}
	return domain.RestoreProductGallery(productID, version, media, previews), true, nil
}

func loadGallery(ctx context.Context, queries *db.Queries, productID string) ([]domain.ProductMedia, []domain.ProductPreview, error) {
	mediaRows, err := queries.ListProductMedia(ctx, productID)
	if err != nil {
		return nil, nil, fmt.Errorf("store: đọc ảnh sản phẩm: %w", err)
	}
	media := make([]domain.ProductMedia, 0, len(mediaRows))
	for _, row := range mediaRows {
		item := domain.ProductMedia{MediaID: row.MediaID, VariantID: valueOf(row.VariantID)}
		if err := json.Unmarshal(row.Alt, &item.Alt); err != nil {
			return nil, nil, fmt.Errorf("store: giải alt ảnh: %w", err)
		}
		media = append(media, item)
	}
	previewRows, err := queries.ListProductPreviews(ctx, productID)
	if err != nil {
		return nil, nil, fmt.Errorf("store: đọc asset xem trước: %w", err)
	}
	previews := make([]domain.ProductPreview, 0, len(previewRows))
	for _, row := range previewRows {
		previews = append(previews, domain.ProductPreview{Sha256: row.Sha256, VariantID: valueOf(row.VariantID)})
	}
	return media, previews, nil
}

// Add lưu bộ media mới.
func (GalleryRepository) Add(ctx context.Context, gallery *domain.ProductGallery) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertGallery(ctx, gallery.ProductID()); err != nil {
		return fmt.Errorf("store: thêm bộ media: %w", err)
	}
	return saveGallery(ctx, queries, gallery)
}

// Update thay toàn bộ ảnh và asset xem trước nếu version khớp; lệch → domain.ErrVersionConflict.
func (GalleryRepository) Update(ctx context.Context, gallery *domain.ProductGallery) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.BumpGalleryVersion(ctx, db.BumpGalleryVersionParams{ProductID: gallery.ProductID(), Version: gallery.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật bộ media: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return saveGallery(ctx, queries, gallery)
}

func saveGallery(ctx context.Context, queries *db.Queries, gallery *domain.ProductGallery) error {
	productID := gallery.ProductID()
	if err := errors.Join(queries.DeleteProductMedia(ctx, productID), queries.DeleteProductPreviews(ctx, productID)); err != nil {
		return fmt.Errorf("store: xoá media cũ: %w", err)
	}
	for position, item := range gallery.Media() {
		rowID := uuid.Must(uuid.NewV7()).String()
		if err := queries.InsertProductMedia(ctx, db.InsertProductMediaParams{ID: rowID, ProductID: productID, VariantID: nullable(item.VariantID),
			MediaID: item.MediaID, Position: int32(position)}); err != nil {
			return fmt.Errorf("store: thêm ảnh: %w", err)
		}
		for _, alt := range item.Alt {
			if err := queries.InsertProductMediaAlt(ctx, db.InsertProductMediaAltParams{MediaRowID: rowID, Locale: alt.Locale, Text: alt.Text}); err != nil {
				return fmt.Errorf("store: thêm alt ảnh: %w", err)
			}
		}
	}
	for position, preview := range gallery.Previews() {
		if err := queries.InsertProductPreview(ctx, db.InsertProductPreviewParams{ID: uuid.Must(uuid.NewV7()).String(), ProductID: productID,
			VariantID: nullable(preview.VariantID), Sha256: preview.Sha256, Position: int32(position)}); err != nil {
			return fmt.Errorf("store: thêm asset xem trước: %w", err)
		}
	}
	return nil
}

// Upload cài query.FileReader.
func (reader *Reader) Upload(ctx context.Context, id string) (query.UploadView, bool, error) {
	row, err := reader.queries.GetFileUpload(ctx, id)
	if ok, err := found(err, "đọc upload"); !ok {
		return query.UploadView{}, false, err
	}
	return query.UploadView{ID: row.ID, Purpose: row.Purpose, FileName: row.FileName, ContentType: row.ContentType, Size: row.DeclaredSize, Status: row.Status,
		RejectReason: valueOf(row.RejectReason), Sha256: valueOf(row.Sha256), CreatedAt: row.CreatedAt}, true, nil
}

// ProductFiles cài query.FileReader.
func (reader *Reader) ProductFiles(ctx context.Context, productID string) ([]query.DigitalFileView, error) {
	rows, err := reader.queries.ListDigitalFilesByProduct(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("store: đọc file số: %w", err)
	}
	parts, err := loadFileParts(ctx, reader.queries, rows)
	if err != nil {
		return nil, err
	}
	views := make([]query.DigitalFileView, 0, len(rows))
	for _, row := range rows {
		views = append(views, query.DigitalFileView{ID: row.ID, ProductID: row.ProductID, VariantID: valueOf(row.VariantID), Name: row.Name, Version: row.Version,
			Versions: parts.versions[row.ID], Source: parts.sources[row.ID], License: parts.licenses[row.ID]})
	}
	return views, nil
}

// ProductMedia cài query.GalleryReader.
func (reader *Reader) ProductMedia(ctx context.Context, productID string) (query.ProductMediaView, bool, error) {
	exists, err := reader.queries.ProductExists(ctx, productID)
	if err != nil {
		return query.ProductMediaView{}, false, fmt.Errorf("store: kiểm sản phẩm: %w", err)
	}
	if !exists {
		return query.ProductMediaView{}, false, nil
	}
	version, err := reader.queries.GetGalleryVersion(ctx, productID)
	if _, err := found(err, "đọc bộ media"); err != nil {
		return query.ProductMediaView{}, false, err
	}
	media, previews, err := loadGallery(ctx, reader.queries, productID)
	if err != nil {
		return query.ProductMediaView{}, false, err
	}
	return query.ProductMediaView{Version: version, Media: media, Previews: previews}, true, nil
}
