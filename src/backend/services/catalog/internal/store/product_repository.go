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

	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// ProductRepository cài app.ProductRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type ProductRepository struct{}

// variantDocument là một biến thể trong cột jsonb variants của GetProductForUpdate.
type variantDocument struct {
	ID           string                  `json:"id"`
	SKU          string                  `json:"sku"`
	TrackingMode string                  `json:"trackingMode"`
	SupplyMethod string                  `json:"supplyMethod"`
	Active       bool                    `json:"active"`
	WeightGrams  *int32                  `json:"weightGrams"`
	LengthMm     *int32                  `json:"lengthMm"`
	WidthMm      *int32                  `json:"widthMm"`
	HeightMm     *int32                  `json:"heightMm"`
	Images       []string                `json:"images"`
	Price        *int64                  `json:"price"`
	Options      []domain.AttributeUsage `json:"options"`
	Cost         *domain.CostEstimate    `json:"cost"`
}

// GetForUpdate tải sản phẩm bằng SELECT … FOR UPDATE kèm bảng con; không có → domain.ErrProductNotFound.
func (ProductRepository) GetForUpdate(ctx context.Context, id string) (*domain.Product, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetProductForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrProductNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải sản phẩm: %w", err)
	}
	state := domain.ProductState{ID: row.ID, ProductTypeID: row.ProductTypeID, CategoryID: row.CategoryID, Status: row.Status, Version: row.Version,
		Submitter: row.Submitter}
	var variants []variantDocument
	if err := errors.Join(json.Unmarshal(row.Translations, &state.Translations), json.Unmarshal(row.SlugHistory, &state.SlugHistory),
		json.Unmarshal(row.AttributeValues, &state.AttributeValues), json.Unmarshal(row.TaxonIds, &state.TaxonIDs), json.Unmarshal(row.Variants, &variants),
		json.Unmarshal(row.Usage, &state.Usage), json.Unmarshal(row.Claims, &state.Claims)); err != nil {
		return nil, fmt.Errorf("store: giải jsonb sản phẩm: %w", err)
	}
	for _, variant := range variants {
		state.Variants = append(state.Variants, domain.Variant{ID: variant.ID, SKU: variant.SKU, Options: variant.Options, Active: variant.Active,
			Price: variant.Price, Cost: variant.Cost, Data: domain.VariantData{TrackingMode: variant.TrackingMode, SupplyMethod: variant.SupplyMethod,
				WeightGrams: variant.WeightGrams, LengthMm: variant.LengthMm, WidthMm: variant.WidthMm, HeightMm: variant.HeightMm, Images: variant.Images}})
	}
	return domain.RestoreProduct(state), nil
}

// AnySlugTaken báo có slug nào trong texts đã được sản phẩm khác productID dùng ở cùng locale.
func (ProductRepository) AnySlugTaken(ctx context.Context, productID string, texts []domain.ProductText) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	keys := make([]string, 0, len(texts))
	for _, text := range texts {
		keys = append(keys, text.Locale+" "+text.Slug)
	}
	taken, err := queries.ProductSlugTaken(ctx, db.ProductSlugTakenParams{ProductID: productID, Keys: keys})
	if err != nil {
		return false, fmt.Errorf("store: kiểm slug sản phẩm: %w", err)
	}
	return taken, nil
}

// SKUTaken báo SKU đã được biến thể khác variantID dùng.
func (ProductRepository) SKUTaken(ctx context.Context, variantID, sku string) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	taken, err := queries.SKUTaken(ctx, db.SKUTakenParams{Sku: sku, VariantID: variantID})
	if err != nil {
		return false, fmt.Errorf("store: kiểm SKU: %w", err)
	}
	return taken, nil
}

// Add chèn sản phẩm mới kèm bảng con.
func (ProductRepository) Add(ctx context.Context, product *domain.Product) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertProduct(ctx, db.InsertProductParams{ID: product.ID(), ProductTypeID: product.ProductTypeID(), CategoryID: product.CategoryID(),
		Status: product.Status(), Version: product.Version()}); err != nil {
		return fmt.Errorf("store: thêm sản phẩm: %w", err)
	}
	return writeProductChildren(ctx, queries, product)
}

// Update lưu sản phẩm khi version trong DB vẫn bằng product.Version() (tăng version) rồi đồng bộ bảng con và search_document;
// lệch → domain.ErrVersionConflict.
func (ProductRepository) Update(ctx context.Context, product *domain.Product) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateProduct(ctx, db.UpdateProductParams{ID: product.ID(), ProductTypeID: product.ProductTypeID(),
		CategoryID: product.CategoryID(), Status: product.Status(), Version: product.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật sản phẩm: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return writeProductChildren(ctx, queries, product)
}

// writeProductChildren đồng bộ bảng con với aggregate: thay hết bản dịch, lịch sử slug, giá trị thuộc tính, taxon, thông tin sử
// dụng, tuyên bố; upsert biến thể (tổ hợp chỉ thêm khi tạo) và chi phí; thêm lịch sử trạng thái/giá mới; dựng lại search_document.
func writeProductChildren(ctx context.Context, queries *db.Queries, product *domain.Product) error {
	id := product.ID()
	if err := queries.DeleteProductTranslations(ctx, id); err != nil {
		return fmt.Errorf("store: xoá bản dịch sản phẩm: %w", err)
	}
	for _, text := range product.Translations() {
		if err := queries.InsertProductTranslation(ctx, db.InsertProductTranslationParams{ProductID: id, Locale: text.Locale, Name: text.Name,
			Description: nullable(text.Description), Slug: text.Slug, SeoTitle: nullable(text.SeoTitle), SeoDescription: nullable(text.SeoDescription)}); err != nil {
			return writeError(err, "product_translation_slug", domain.ErrProductSlugTaken, "ghi bản dịch sản phẩm")
		}
	}
	if err := queries.DeleteProductSlugHistory(ctx, id); err != nil {
		return fmt.Errorf("store: xoá lịch sử slug sản phẩm: %w", err)
	}
	for _, redirect := range product.SlugHistory() {
		if err := queries.InsertProductSlugHistory(ctx, db.InsertProductSlugHistoryParams{ProductID: id, Locale: redirect.Locale, Slug: redirect.Slug,
			ReplacedAt: redirect.ReplacedAt}); err != nil {
			return fmt.Errorf("store: ghi lịch sử slug sản phẩm: %w", err)
		}
	}
	if err := queries.DeleteProductAttributeValues(ctx, id); err != nil {
		return fmt.Errorf("store: xoá giá trị thuộc tính: %w", err)
	}
	for _, value := range product.AttributeValues() {
		if err := queries.InsertProductAttributeValue(ctx, db.InsertProductAttributeValueParams{ProductID: id, AttributeID: value.AttributeID, Value: value.Value}); err != nil {
			return fmt.Errorf("store: ghi giá trị thuộc tính: %w", err)
		}
	}
	if err := queries.DeleteProductTaxa(ctx, id); err != nil {
		return fmt.Errorf("store: xoá taxon của sản phẩm: %w", err)
	}
	for _, taxonID := range product.TaxonIDs() {
		if err := queries.InsertProductTaxon(ctx, db.InsertProductTaxonParams{ProductID: id, TaxonID: taxonID}); err != nil {
			return fmt.Errorf("store: gắn taxon: %w", err)
		}
	}
	for _, variant := range product.Variants() {
		if err := writeVariant(ctx, queries, id, variant); err != nil {
			return err
		}
	}
	for _, change := range product.PriceChanges() {
		if err := queries.InsertVariantPrice(ctx, db.InsertVariantPriceParams{ID: newRowID(), VariantID: change.VariantID, Price: change.Price,
			ChangedBy: change.ChangedBy, ChangedAt: change.ChangedAt}); err != nil {
			return fmt.Errorf("store: ghi lịch sử giá: %w", err)
		}
	}
	for _, change := range product.StatusChanges() {
		if err := queries.InsertStatusChange(ctx, db.InsertStatusChangeParams{ID: newRowID(), ProductID: id, FromStatus: change.From, ToStatus: change.To,
			Actor: change.Actor, Reason: nullable(change.Reason), ChangedAt: change.ChangedAt}); err != nil {
			return fmt.Errorf("store: ghi lịch sử trạng thái: %w", err)
		}
	}
	if err := writeSafety(ctx, queries, product); err != nil {
		return err
	}
	if err := queries.DeleteSearchDocuments(ctx, id); err != nil {
		return fmt.Errorf("store: xoá search_document: %w", err)
	}
	if err := queries.InsertSearchDocuments(ctx, id); err != nil {
		return fmt.Errorf("store: dựng search_document: %w", err)
	}
	return nil
}

func writeVariant(ctx context.Context, queries *db.Queries, productID string, variant domain.Variant) error {
	images := variant.Data.Images
	if images == nil {
		images = []string{}
	}
	if err := queries.UpsertProductVariant(ctx, db.UpsertProductVariantParams{ID: variant.ID, ProductID: productID, Sku: variant.SKU,
		TrackingMode: variant.Data.TrackingMode, Active: variant.Active, WeightGrams: variant.Data.WeightGrams, LengthMm: variant.Data.LengthMm,
		WidthMm: variant.Data.WidthMm, HeightMm: variant.Data.HeightMm, Images: images, SupplyMethod: variant.Data.SupplyMethod, Price: variant.Price}); err != nil {
		return writeError(err, "product_variant_sku", domain.ErrSKUTaken, "ghi biến thể")
	}
	for _, option := range variant.Options {
		if err := queries.InsertVariantOption(ctx, db.InsertVariantOptionParams{VariantID: variant.ID, AttributeID: option.AttributeID, Value: option.Value}); err != nil {
			return fmt.Errorf("store: ghi tổ hợp biến thể: %w", err)
		}
	}
	if cost := variant.Cost; cost != nil {
		if err := queries.UpsertVariantCost(ctx, db.UpsertVariantCostParams{VariantID: variant.ID, Material: cost.Material, Machine: cost.Machine,
			Labor: cost.Labor, Parts: cost.Parts, PostProcessing: cost.PostProcessing, Waste: cost.Waste, Packaging: cost.Packaging}); err != nil {
			return fmt.Errorf("store: ghi chi phí biến thể: %w", err)
		}
	}
	return nil
}

// writeSafety thay hết thông tin sử dụng và tuyên bố an toàn (tuyên bố được cấp id mới mỗi lần lưu, thứ tự = vị trí).
func writeSafety(ctx context.Context, queries *db.Queries, product *domain.Product) error {
	id := product.ID()
	if err := queries.DeleteProductUsage(ctx, id); err != nil {
		return fmt.Errorf("store: xoá thông tin sử dụng: %w", err)
	}
	for _, usage := range product.Usage() {
		if err := queries.InsertProductUsage(ctx, db.InsertProductUsageParams{ProductID: id, Locale: usage.Locale, Text: usage.Text}); err != nil {
			return fmt.Errorf("store: ghi thông tin sử dụng: %w", err)
		}
	}
	if err := queries.DeleteProductClaims(ctx, id); err != nil {
		return fmt.Errorf("store: xoá tuyên bố an toàn: %w", err)
	}
	for position, claim := range product.Claims() {
		claimID := newRowID()
		if err := queries.InsertProductClaim(ctx, db.InsertProductClaimParams{ID: claimID, ProductID: id, SortOrder: int32(position), Kind: claim.Kind,
			EvidenceUploadID: claim.EvidenceUploadID}); err != nil {
			return fmt.Errorf("store: ghi tuyên bố an toàn: %w", err)
		}
		for _, statement := range claim.Statements {
			if err := queries.InsertProductClaimTranslation(ctx, db.InsertProductClaimTranslationParams{ClaimID: claimID, Locale: statement.Locale,
				Statement: statement.Text}); err != nil {
				return fmt.Errorf("store: ghi nội dung tuyên bố: %w", err)
			}
		}
	}
	return nil
}

// newRowID sinh UUIDv7 cho dòng lịch sử/tuyên bố mà domain không đặt id. ponytail: uuid.NewV7 chỉ lỗi khi nguồn ngẫu nhiên của
// hệ điều hành hỏng; khi đó dừng hẳn.
func newRowID() string {
	id, err := uuid.NewV7()
	if err != nil {
		panic(fmt.Errorf("store: sinh UUIDv7: %w", err))
	}
	return id.String()
}

// ProductRevisionRepository cài app.ProductRevisionRepository bằng sqlc trên transaction của uow.Do. Dùng chung an toàn.
// Cột prices/safety giữ dạng JSON của bản .NET (khoá PascalCase) để đọc được dòng cũ.
type ProductRevisionRepository struct{}

type priceProposalDocument struct {
	VariantID string `json:"VariantId"`
	Price     int64  `json:"Price"`
}

type localizedTextDocument struct {
	Locale string `json:"Locale"`
	Text   string `json:"Text"`
}

type claimDocument struct {
	Kind             string                  `json:"Kind"`
	EvidenceUploadID string                  `json:"EvidenceUploadId"`
	Statements       []localizedTextDocument `json:"Statements"`
}

type safetyProposalDocument struct {
	Usage  []localizedTextDocument `json:"Usage"`
	Claims []claimDocument         `json:"Claims"`
}

func toTextDocuments(texts []domain.LocalizedText) []localizedTextDocument {
	documents := make([]localizedTextDocument, 0, len(texts))
	for _, text := range texts {
		documents = append(documents, localizedTextDocument(text))
	}
	return documents
}

func fromTextDocuments(documents []localizedTextDocument) []domain.LocalizedText {
	texts := make([]domain.LocalizedText, 0, len(documents))
	for _, document := range documents {
		texts = append(texts, domain.LocalizedText(document))
	}
	return texts
}

// revisionFromRow dựng bản sửa từ dòng product_revision.
func revisionFromRow(row db.ProductRevision) (*domain.ProductRevision, error) {
	var prices []priceProposalDocument
	if err := json.Unmarshal(row.Prices, &prices); err != nil {
		return nil, fmt.Errorf("store: giải giá bản sửa: %w", err)
	}
	proposals := make([]domain.PriceProposal, 0, len(prices))
	for _, price := range prices {
		proposals = append(proposals, domain.PriceProposal(price))
	}
	var safety *domain.SafetyProposal
	if len(row.Safety) > 0 && string(row.Safety) != "null" {
		var document safetyProposalDocument
		if err := json.Unmarshal(row.Safety, &document); err != nil {
			return nil, fmt.Errorf("store: giải hồ sơ an toàn bản sửa: %w", err)
		}
		safety = &domain.SafetyProposal{Usage: fromTextDocuments(document.Usage)}
		for _, claim := range document.Claims {
			safety.Claims = append(safety.Claims, domain.SafetyClaim{Kind: claim.Kind, EvidenceUploadID: claim.EvidenceUploadID,
				Statements: fromTextDocuments(claim.Statements)})
		}
	}
	return domain.RestoreProductRevision(row.ID, row.ProductID, row.Status, row.CreatedBy, valueOf(row.SubmittedBy), valueOf(row.RejectReason),
		proposals, safety, row.Version), nil
}

// revisionDocuments mã hoá giá và hồ sơ an toàn đề xuất (safety nil = NULL).
func revisionDocuments(revision *domain.ProductRevision) (prices, safety []byte, err error) {
	documents := make([]priceProposalDocument, 0, len(revision.Prices()))
	for _, proposal := range revision.Prices() {
		documents = append(documents, priceProposalDocument(proposal))
	}
	if prices, err = json.Marshal(documents); err != nil {
		return nil, nil, fmt.Errorf("store: mã hoá giá bản sửa: %w", err)
	}
	if proposal := revision.Safety(); proposal != nil {
		document := safetyProposalDocument{Usage: toTextDocuments(proposal.Usage), Claims: make([]claimDocument, 0, len(proposal.Claims))}
		for _, claim := range proposal.Claims {
			document.Claims = append(document.Claims, claimDocument{Kind: claim.Kind, EvidenceUploadID: claim.EvidenceUploadID,
				Statements: toTextDocuments(claim.Statements)})
		}
		if safety, err = json.Marshal(document); err != nil {
			return nil, nil, fmt.Errorf("store: mã hoá hồ sơ an toàn bản sửa: %w", err)
		}
	}
	return prices, safety, nil
}

// GetOpenForUpdate tải và khoá bản sửa chưa applied; không có → domain.ErrRevisionNotFound.
func (ProductRevisionRepository) GetOpenForUpdate(ctx context.Context, productID string) (*domain.ProductRevision, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetOpenRevisionForUpdate(ctx, productID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrRevisionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải bản sửa: %w", err)
	}
	return revisionFromRow(row)
}

// Add chèn bản sửa mới.
func (ProductRevisionRepository) Add(ctx context.Context, revision *domain.ProductRevision) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	prices, safety, err := revisionDocuments(revision)
	if err != nil {
		return err
	}
	if err := queries.InsertRevision(ctx, db.InsertRevisionParams{ID: revision.ID(), ProductID: revision.ProductID(), Status: revision.Status(),
		CreatedBy: revision.CreatedBy(), SubmittedBy: nullable(revision.SubmittedBy()), RejectReason: nullable(revision.RejectReason()),
		Prices: prices, Safety: safety, Version: revision.Version()}); err != nil {
		return fmt.Errorf("store: thêm bản sửa: %w", err)
	}
	return nil
}

// Update lưu bản sửa khi version trong DB vẫn bằng revision.Version(); lệch → domain.ErrVersionConflict.
func (ProductRevisionRepository) Update(ctx context.Context, revision *domain.ProductRevision) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	prices, safety, err := revisionDocuments(revision)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateRevision(ctx, db.UpdateRevisionParams{ID: revision.ID(), Status: revision.Status(), SubmittedBy: nullable(revision.SubmittedBy()),
		RejectReason: nullable(revision.RejectReason()), Prices: prices, Safety: safety, Version: revision.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật bản sửa: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}

// ProductEvidence cài app.ProductEvidence bằng query trên bảng của phần upload/media/file số (chưa port sang Go ở #622) trong
// transaction của uow.Do. Dùng chung an toàn.
// ponytail: luật thiếu quyền file số chép từ DigitalFile.PublishBlocker vào SQL; chuyển về aggregate DigitalFile khi port #623.
type ProductEvidence struct{}

// EvidenceReady báo mọi uploadIDs (không trùng) là tệp căn cứ đã đạt kiểm.
func (ProductEvidence) EvidenceReady(ctx context.Context, uploadIDs []string) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	ready, err := queries.CountReadyEvidence(ctx, uploadIDs)
	if err != nil {
		return false, fmt.Errorf("store: kiểm tệp căn cứ: %w", err)
	}
	return ready == int64(len(uploadIDs)), nil
}

// HasMedia báo sản phẩm có ít nhất một ảnh trong bộ ảnh công khai.
func (ProductEvidence) HasMedia(ctx context.Context, productID string) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	has, err := queries.ProductHasMedia(ctx, productID)
	if err != nil {
		return false, fmt.Errorf("store: kiểm ảnh sản phẩm: %w", err)
	}
	return has, nil
}

// FileRightsBlockers trả id file số của sản phẩm còn thiếu hồ sơ quyền để bán tính tới ngày today (theo UTC).
func (ProductEvidence) FileRightsBlockers(ctx context.Context, productID string, today time.Time) ([]string, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := queries.ListFileRightsBlockers(ctx, db.ListFileRightsBlockersParams{ProductID: productID, Today: pgtype.Date{Time: today.UTC(), Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("store: kiểm quyền file số: %w", err)
	}
	return ids, nil
}
