package command

import (
	"context"
	"errors"
	"slices"

	"minibox/pkg/authz"
	"minibox/pkg/currentuser"
	"minibox/services/catalog/contracts"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// MaxProductTaxa là số bộ sưu tập (hoặc thẻ) tối đa trong một lệnh gắn taxon cho sản phẩm.
const MaxProductTaxa = 100

// CreateProductInput là dữ liệu tạo sản phẩm nháp: nhóm và danh mục đang hoạt động, bản dịch (bắt buộc có vi), giá trị
// thuộc tính mô tả theo bộ thuộc tính của nhóm.
type CreateProductInput struct {
	ProductTypeID string
	CategoryID    string
	Translations  []domain.ProductText
	Attributes    []domain.AttributeValueInput
}

// Validate kiểm 1..MaxTranslations bản dịch, tối đa MaxAttributes thuộc tính và MaxValues giá trị mỗi thuộc tính; sai trả
// domain.ErrValidationFailed.
func (input CreateProductInput) Validate() error {
	return validateProduct(input.Translations, input.Attributes)
}

// UpdateProductInput là dữ liệu sửa sản phẩm (thay trọn bản dịch và giá trị thuộc tính).
type UpdateProductInput struct {
	ID            string
	ProductTypeID string
	CategoryID    string
	Translations  []domain.ProductText
	Attributes    []domain.AttributeValueInput
	Version       int64
}

// Validate kiểm như CreateProductInput.Validate.
func (input UpdateProductInput) Validate() error {
	return validateProduct(input.Translations, input.Attributes)
}

func validateProduct(translations []domain.ProductText, attributes []domain.AttributeValueInput) error {
	if err := validateTranslationCount(len(translations)); err != nil {
		return err
	}
	if len(attributes) > MaxAttributes || slices.ContainsFunc(attributes, func(attribute domain.AttributeValueInput) bool { return len(attribute.Values) > MaxValues }) {
		return domain.ErrValidationFailed
	}
	return nil
}

// SetProductTaxaInput là trọn danh sách bộ sưu tập (Kind collection) hoặc thẻ (Kind tag) mới của sản phẩm; loại kia giữ nguyên.
type SetProductTaxaInput struct {
	Kind      string
	ProductID string
	TaxonIDs  []string
}

// Validate kiểm loại hợp lệ và tối đa MaxProductTaxa id. Lỗi: domain.ErrTaxonKindInvalid, domain.ErrValidationFailed.
func (input SetProductTaxaInput) Validate() error {
	if !domain.IsValidTaxonKind(input.Kind) {
		return domain.ErrTaxonKindInvalid
	}
	if len(input.TaxonIDs) > MaxProductTaxa {
		return domain.ErrValidationFailed
	}
	return nil
}

// SetProductSafetyInput là hồ sơ an toàn mới của sản phẩm (thay trọn thông tin sử dụng và tuyên bố).
type SetProductSafetyInput struct {
	ProductID string
	Usage     []domain.LocalizedText
	Claims    []domain.SafetyClaim
	Version   int64
}

// Validate kiểm tối đa MaxTranslations bản thông tin sử dụng, domain.MaxClaims tuyên bố, MaxTranslations nội dung mỗi tuyên
// bố; sai trả domain.ErrValidationFailed.
func (input SetProductSafetyInput) Validate() error {
	if len(input.Usage) > MaxTranslations || len(input.Claims) > domain.MaxClaims ||
		slices.ContainsFunc(input.Claims, func(claim domain.SafetyClaim) bool { return len(claim.Statements) > MaxTranslations }) {
		return domain.ErrValidationFailed
	}
	return nil
}

// Products gom các lệnh ghi sản phẩm, biến thể, xuất bản và bản sửa; mỗi lệnh kiểm quyền riêng, chạy trong một transaction
// và ghi audit mỗi event. Lock luôn theo thứ tự sản phẩm → nhóm/danh mục → bản sửa để hai lệnh không chờ chéo nhau.
type Products struct {
	unitOfWork app.UnitOfWork
	products   app.ProductRepository
	revisions  app.ProductRevisionRepository
	types      app.ProductTypeRepository
	categories app.CategoryRepository
	taxa       app.TaxonRepository
	evidence   app.ProductEvidence
	files      app.DigitalFileRepository
	events     app.EventPublisher
	now        app.Clock
}

// ProductPorts là các port Products cần (gom để constructor không dài).
type ProductPorts struct {
	UnitOfWork app.UnitOfWork
	Products   app.ProductRepository
	Revisions  app.ProductRevisionRepository
	Types      app.ProductTypeRepository
	Categories app.CategoryRepository
	Taxa       app.TaxonRepository
	Evidence   app.ProductEvidence
	Files      app.DigitalFileRepository
	Events     app.EventPublisher
	Now        app.Clock
}

// NewProducts ghép handler từ các port (gọi ở cmd/catalog).
func NewProducts(ports ProductPorts) *Products {
	return &Products{unitOfWork: ports.UnitOfWork, products: ports.Products, revisions: ports.Revisions, types: ports.Types,
		categories: ports.Categories, taxa: ports.Taxa, evidence: ports.Evidence, files: ports.Files, events: ports.Events, now: ports.Now}
}

// Create tạo sản phẩm nháp; trả id mới. Lỗi: domain.ErrValidationFailed; authz.ErrForbidden; domain.ErrProductTypeNotFound,
// domain.ErrCategoryNotFound (không có hoặc đã xóa); lỗi của domain.NewProduct; domain.ErrProductSlugTaken.
func (handler *Products) Create(ctx context.Context, input CreateProductInput) (string, error) {
	if err := input.Validate(); err != nil {
		return "", err
	}
	if err := authz.Ensure(ctx, app.PermissionProductManage, ""); err != nil {
		return "", err
	}
	var id string
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		productType, err := handler.activeType(ctx, input.ProductTypeID, "")
		if err != nil {
			return err
		}
		if err := handler.ensureCategory(ctx, input.CategoryID, ""); err != nil {
			return err
		}
		product, err := domain.NewProduct(newID(), productType, input.CategoryID, input.Translations, input.Attributes, handler.now())
		if err != nil {
			return err
		}
		if err := handler.ensureSlugsFree(ctx, product); err != nil {
			return err
		}
		if err := handler.products.Add(ctx, product); err != nil {
			return err
		}
		id = product.ID()
		return handler.writeProductEvents(ctx, product.PullEvents())
	})
	return id, err
}

// Update sửa nhóm, danh mục, bản dịch, giá trị thuộc tính; nhóm/danh mục đã xóa chỉ được giữ nếu đang là của sản phẩm.
// Lỗi: như Create; domain.ErrProductNotFound; domain.ErrProductTypeLocked; domain.ErrVersionConflict.
func (handler *Products) Update(ctx context.Context, input UpdateProductInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionProductManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		productType, err := handler.activeType(ctx, input.ProductTypeID, product.ProductTypeID())
		if err != nil {
			return err
		}
		if err := handler.ensureCategory(ctx, input.CategoryID, product.CategoryID()); err != nil {
			return err
		}
		if err := product.Update(productType, input.CategoryID, input.Translations, input.Attributes, handler.now()); err != nil {
			return err
		}
		if err := handler.ensureSlugsFree(ctx, product); err != nil {
			return err
		}
		return handler.save(ctx, product, input.Version)
	})
}

// SetTaxa thay trọn bộ sưu tập (hoặc thẻ) của sản phẩm, giữ nguyên loại kia; không kiểm phiên bản. Lỗi:
// domain.ErrTaxonKindInvalid, domain.ErrValidationFailed; authz.ErrForbidden (cần app.PermissionCollectionManage);
// domain.ErrProductNotFound; domain.ErrTaxonNotFound (id không phải taxon đang hoạt động thuộc loại này).
func (handler *Products) SetTaxa(ctx context.Context, input SetProductTaxaInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionCollectionManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, input.ProductID)
		if err != nil {
			return err
		}
		ids := uniqueIDs(input.TaxonIDs)
		if len(ids) > 0 {
			active, err := handler.taxa.CountActive(ctx, input.Kind, ids)
			if err != nil {
				return err
			}
			if active != len(ids) {
				return domain.ErrTaxonNotFound
			}
		}
		sameKind, err := handler.taxa.OfKind(ctx, input.Kind, product.TaxonIDs())
		if err != nil {
			return err
		}
		next := slices.DeleteFunc(product.TaxonIDs(), func(id string) bool { return slices.Contains(sameKind, id) })
		product.SetTaxa(append(next, ids...), handler.now())
		if err := handler.products.Update(ctx, product); err != nil {
			return err
		}
		return handler.writeProductEvents(ctx, product.PullEvents())
	})
}

// SetSafety thay hồ sơ an toàn; sản phẩm đang bán thì ghi vào bản sửa chờ duyệt (bản đang bán giữ nguyên, không kiểm phiên
// bản sản phẩm). Lỗi: domain.ErrValidationFailed; authz.ErrForbidden; domain.ErrProductNotFound; domain.ErrClaimEvidenceMissing
// (upload không phải tệp căn cứ đã đạt kiểm); lỗi của Product.SetSafety/ProductRevision.StageSafety; domain.ErrVersionConflict.
func (handler *Products) SetSafety(ctx context.Context, input SetProductSafetyInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionProductManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, input.ProductID)
		if err != nil {
			return err
		}
		if err := handler.ensureClaimEvidence(ctx, product, input.Claims); err != nil {
			return err
		}
		if product.Status() == domain.ProductStatusPublished {
			return handler.stage(ctx, product, func(revision *domain.ProductRevision) error { return revision.StageSafety(input.Usage, input.Claims) })
		}
		if err := product.SetSafety(input.Usage, input.Claims); err != nil {
			return err
		}
		return handler.save(ctx, product, input.Version)
	})
}

// ensureClaimEvidence kiểm mọi tệp căn cứ của claims là upload evidence đã đạt kiểm; tệp chưa gắn vào sản phẩm phải do người
// gọi tải lên (finding 595.58), tệp đang gắn thì giữ được dù người khác tải. Sai trả domain.ErrClaimEvidenceMissing.
func (handler *Products) ensureClaimEvidence(ctx context.Context, product *domain.Product, claims []domain.SafetyClaim) error {
	var attached, kept, added []string
	for _, claim := range product.Claims() {
		attached = append(attached, claim.EvidenceUploadID)
	}
	for _, claim := range claims {
		switch {
		case claim.EvidenceUploadID == "":
		case slices.Contains(attached, claim.EvidenceUploadID):
			kept = append(kept, claim.EvidenceUploadID)
		default:
			added = append(added, claim.EvidenceUploadID)
		}
	}
	if err := handler.requireEvidence(ctx, uniqueIDs(kept), ""); err != nil {
		return err
	}
	return handler.requireEvidence(ctx, uniqueIDs(added), actor(ctx))
}

// requireEvidence trả domain.ErrClaimEvidenceMissing nếu ids (không trùng) không đều là tệp căn cứ đạt kiểm của owner (rỗng = ai
// tải cũng được).
func (handler *Products) requireEvidence(ctx context.Context, ids []string, owner string) error {
	if len(ids) == 0 {
		return nil
	}
	ready, err := handler.evidence.EvidenceReady(ctx, ids, owner)
	if err != nil {
		return err
	}
	if !ready {
		return domain.ErrClaimEvidenceMissing
	}
	return nil
}

// activeType tải (khoá) nhóm id; nhóm đã xóa chỉ được dùng nếu là current (nhóm hiện tại của sản phẩm).
func (handler *Products) activeType(ctx context.Context, id, current string) (*domain.ProductType, error) {
	productType, err := handler.types.GetForUpdate(ctx, id)
	if err != nil {
		return nil, err
	}
	if productType.ArchivedAt() != nil && id != current {
		return nil, domain.ErrProductTypeNotFound
	}
	return productType, nil
}

// ensureCategory kiểm danh mục id có và đang hoạt động (đã xóa chỉ được giữ nếu là current); khoá tới hết transaction để
// không bị xóa song song.
func (handler *Products) ensureCategory(ctx context.Context, id, current string) error {
	category, err := handler.categories.GetForUpdate(ctx, id)
	if err != nil {
		return err
	}
	if category.ArchivedAt() != nil && id != current {
		return domain.ErrCategoryNotFound
	}
	return nil
}

func (handler *Products) ensureSlugsFree(ctx context.Context, product *domain.Product) error {
	taken, err := handler.products.AnySlugTaken(ctx, product.ID(), product.Translations())
	if err != nil {
		return err
	}
	if taken {
		return domain.ErrProductSlugTaken
	}
	return nil
}

// writeProductEvents ghi audit mỗi event của sản phẩm và phát catalog.VariantChanged.v1 qua outbox cho mỗi event biến thể,
// cùng transaction đang mở ở ctx.
func (handler *Products) writeProductEvents(ctx context.Context, events []domain.Event) error {
	if err := writeEvents(ctx, events); err != nil {
		return err
	}
	for _, event := range events {
		payload, ok := event.Payload.(domain.VariantPayload)
		if event.Action != domain.VariantChangedAction || !ok {
			continue
		}
		if err := handler.events.Publish(ctx, contracts.VariantChangedType, contracts.VariantChangedV1{VariantID: payload.VariantID,
			ProductID: payload.ProductID, SKU: payload.SKU, TrackingMode: payload.TrackingMode, Active: payload.Active,
			WeightGrams: payload.WeightGrams, LengthMm: payload.LengthMm, WidthMm: payload.WidthMm, HeightMm: payload.HeightMm}); err != nil {
			return err
		}
	}
	return nil
}

// save lưu sản phẩm khi version là phiên bản client đang có, rồi ghi audit.
func (handler *Products) save(ctx context.Context, product *domain.Product, version int64) error {
	if product.Version() != version {
		return domain.ErrVersionConflict
	}
	if err := handler.products.Update(ctx, product); err != nil {
		return err
	}
	return handler.writeProductEvents(ctx, product.PullEvents())
}

// stage ghi thay đổi vào bản sửa đang mở của sản phẩm đang bán (mở bản mới nếu chưa có), không đụng bản đang bán.
func (handler *Products) stage(ctx context.Context, product *domain.Product, change func(*domain.ProductRevision) error) error {
	revision, err := handler.revisions.GetOpenForUpdate(ctx, product.ID())
	opened := errors.Is(err, domain.ErrRevisionNotFound)
	if opened {
		revision, err = domain.NewProductRevision(newID(), product.ID(), actor(ctx)), nil
	}
	if err != nil {
		return err
	}
	if err := change(revision); err != nil {
		return err
	}
	if opened {
		err = handler.revisions.Add(ctx, revision)
	} else {
		err = handler.revisions.Update(ctx, revision)
	}
	if err != nil {
		return err
	}
	return writeEvents(ctx, revision.PullEvents())
}

// actor trả id người gọi; chỉ gọi sau authz.Ensure (đã chắc có người gọi).
func actor(ctx context.Context) string {
	user, _ := currentuser.From(ctx)
	return user.ID
}

// uniqueIDs bỏ id trùng, giữ thứ tự.
func uniqueIDs(ids []string) []string {
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	return unique
}
