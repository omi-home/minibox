package command

import (
	"context"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// CreateTaxonInput là dữ liệu tạo bộ sưu tập/thẻ; Kind là domain.TaxonKindCollection hoặc domain.TaxonKindTag.
type CreateTaxonInput struct {
	Kind         string
	SortOrder    int32
	Translations []domain.Translation
}

// Validate kiểm loại hợp lệ và có 1..MaxTranslations bản dịch. Lỗi: domain.ErrTaxonKindInvalid, domain.ErrValidationFailed.
func (input CreateTaxonInput) Validate() error {
	return validateTaxon(input.Kind, len(input.Translations))
}

// UpdateTaxonInput là dữ liệu sửa thứ tự và bộ bản dịch (thay hết bộ cũ); Kind là loại của đường dẫn, id thuộc loại khác
// coi như không có.
type UpdateTaxonInput struct {
	Kind         string
	ID           string
	SortOrder    int32
	Translations []domain.Translation
	Version      int64
}

// Validate kiểm loại hợp lệ và có 1..MaxTranslations bản dịch. Lỗi: domain.ErrTaxonKindInvalid, domain.ErrValidationFailed.
func (input UpdateTaxonInput) Validate() error {
	return validateTaxon(input.Kind, len(input.Translations))
}

// ArchiveTaxonInput là dữ liệu xóa mềm bộ sưu tập/thẻ; Kind là loại của đường dẫn.
type ArchiveTaxonInput struct {
	Kind    string
	ID      string
	Version int64
}

func validateTaxon(kind string, translations int) error {
	if !domain.IsValidTaxonKind(kind) {
		return domain.ErrTaxonKindInvalid
	}
	return validateTranslationCount(translations)
}

// Taxa gom các lệnh ghi bộ sưu tập/thẻ; mọi lệnh cần app.PermissionCollectionManage và ghi audit mỗi event trong cùng transaction.
type Taxa struct {
	unitOfWork app.UnitOfWork
	taxa       app.TaxonRepository
	now        app.Clock
}

// NewTaxa ghép handler từ các port (gọi ở cmd/catalog).
func NewTaxa(unitOfWork app.UnitOfWork, taxa app.TaxonRepository, now app.Clock) *Taxa {
	return &Taxa{unitOfWork: unitOfWork, taxa: taxa, now: now}
}

// Create tạo bộ sưu tập/thẻ với slug không trùng (trên cả hai loại); trả id mới.
// Lỗi: lỗi của Validate; authz.ErrForbidden; lỗi bản dịch của domain.NewTaxon; domain.ErrTaxonSlugTaken.
// ponytail: kiểm slug trước khi ghi; hai lệnh song song cùng slug vẫn có thể vỡ unique index (500).
func (handler *Taxa) Create(ctx context.Context, input CreateTaxonInput) (string, error) {
	if err := input.Validate(); err != nil {
		return "", err
	}
	if err := authz.Ensure(ctx, app.PermissionCollectionManage, ""); err != nil {
		return "", err
	}
	taxon, err := domain.NewTaxon(newID(), input.Kind, input.SortOrder, input.Translations)
	if err != nil {
		return "", err
	}
	err = handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := handler.ensureSlugsFree(ctx, taxon); err != nil {
			return err
		}
		if err := handler.taxa.Add(ctx, taxon); err != nil {
			return err
		}
		return writeEvents(ctx, taxon.PullEvents())
	})
	if err != nil {
		return "", err
	}
	return taxon.ID(), nil
}

// Update sửa thứ tự và bộ bản dịch; slug đổi thì slug cũ vào lịch sử.
// Lỗi: lỗi của Validate; authz.ErrForbidden; domain.ErrTaxonNotFound (kể cả id thuộc loại khác); lỗi của Taxon.Update;
// domain.ErrTaxonSlugTaken; domain.ErrVersionConflict.
func (handler *Taxa) Update(ctx context.Context, input UpdateTaxonInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionCollectionManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		taxon, err := handler.load(ctx, input.Kind, input.ID)
		if err != nil {
			return err
		}
		if err := taxon.Update(input.SortOrder, input.Translations, handler.now()); err != nil {
			return err
		}
		if err := handler.ensureSlugsFree(ctx, taxon); err != nil {
			return err
		}
		return handler.save(ctx, taxon, input.Version)
	})
}

// Archive xóa mềm; đã xóa thì thành công, không kiểm phiên bản.
// Lỗi: domain.ErrTaxonKindInvalid; authz.ErrForbidden; domain.ErrTaxonNotFound; domain.ErrVersionConflict.
func (handler *Taxa) Archive(ctx context.Context, input ArchiveTaxonInput) error {
	if !domain.IsValidTaxonKind(input.Kind) {
		return domain.ErrTaxonKindInvalid
	}
	if err := authz.Ensure(ctx, app.PermissionCollectionManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		taxon, err := handler.load(ctx, input.Kind, input.ID)
		if err != nil {
			return err
		}
		if taxon.ArchivedAt() != nil {
			return nil
		}
		taxon.Archive(handler.now())
		return handler.save(ctx, taxon, input.Version)
	})
}

// load tải và khoá taxon id thuộc kind; thuộc loại khác coi như không có (domain.ErrTaxonNotFound).
func (handler *Taxa) load(ctx context.Context, kind, id string) (*domain.Taxon, error) {
	taxon, err := handler.taxa.GetForUpdate(ctx, id)
	if err != nil {
		return nil, err
	}
	if taxon.Kind() != kind {
		return nil, domain.ErrTaxonNotFound
	}
	return taxon, nil
}

func (handler *Taxa) ensureSlugsFree(ctx context.Context, taxon *domain.Taxon) error {
	taken, err := handler.taxa.AnySlugTaken(ctx, taxon.ID(), taxon.Translations())
	if err != nil {
		return err
	}
	if taken {
		return domain.ErrTaxonSlugTaken
	}
	return nil
}

func (handler *Taxa) save(ctx context.Context, taxon *domain.Taxon, version int64) error {
	if taxon.Version() != version {
		return domain.ErrVersionConflict
	}
	if err := handler.taxa.Update(ctx, taxon); err != nil {
		return err
	}
	return writeEvents(ctx, taxon.PullEvents())
}
