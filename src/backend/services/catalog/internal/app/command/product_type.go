package command

import (
	"context"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// Giới hạn dữ liệu vào của lệnh nhóm sản phẩm (chặn payload phình; chi tiết do aggregate kiểm).
const (
	MaxAttributes = 100
	MaxValues     = 200
)

// CreateProductTypeInput là dữ liệu tạo nhóm sản phẩm: mã (duy nhất, không đổi), tên theo locale (bắt buộc có vi), bộ thuộc
// tính theo thứ tự.
type CreateProductTypeInput struct {
	Code       string
	SortOrder  int32
	Names      []domain.Label
	Attributes []domain.AttributeSpec
}

// Validate kiểm giới hạn số tên/thuộc tính/giá trị/nhãn; sai trả domain.ErrValidationFailed.
func (input CreateProductTypeInput) Validate() error {
	return validateProductType(input.Names, input.Attributes)
}

// UpdateProductTypeInput là dữ liệu sửa thứ tự, tên và bộ thuộc tính (thay hết bộ cũ, khớp theo mã nên giữ Id).
type UpdateProductTypeInput struct {
	ID         string
	SortOrder  int32
	Names      []domain.Label
	Attributes []domain.AttributeSpec
	Version    int64
}

// Validate kiểm giới hạn số tên/thuộc tính/giá trị/nhãn; sai trả domain.ErrValidationFailed.
func (input UpdateProductTypeInput) Validate() error {
	return validateProductType(input.Names, input.Attributes)
}

// SetProductTypeSafetyInput là hồ sơ an toàn của nhóm: cờ bắt buộc thông tin an toàn và cảnh báo theo locale (thay hết bộ cũ).
type SetProductTypeSafetyInput struct {
	ID                 string
	RequiresSafetyInfo bool
	Warnings           []domain.LocalizedText
	Version            int64
}

// Validate kiểm tối đa MaxTranslations cảnh báo; sai trả domain.ErrValidationFailed.
func (input SetProductTypeSafetyInput) Validate() error {
	if len(input.Warnings) > MaxTranslations {
		return domain.ErrValidationFailed
	}
	return nil
}

// ArchiveProductTypeInput là dữ liệu xóa mềm nhóm sản phẩm.
type ArchiveProductTypeInput struct {
	ID      string
	Version int64
}

func validateProductType(names []domain.Label, attributes []domain.AttributeSpec) error {
	if len(names) == 0 || len(names) > MaxTranslations || len(attributes) > MaxAttributes {
		return domain.ErrValidationFailed
	}
	for _, attribute := range attributes {
		if len(attribute.Labels) > MaxTranslations || len(attribute.Values) > MaxValues {
			return domain.ErrValidationFailed
		}
		for _, value := range attribute.Values {
			if len(value.Labels) > MaxTranslations {
				return domain.ErrValidationFailed
			}
		}
	}
	return nil
}

// ProductTypes gom các lệnh ghi nhóm sản phẩm; mọi lệnh cần app.PermissionAttributeManage và ghi audit mỗi event trong
// cùng transaction.
type ProductTypes struct {
	unitOfWork app.UnitOfWork
	types      app.ProductTypeRepository
	now        app.Clock
}

// NewProductTypes ghép handler từ các port (gọi ở cmd/catalog).
func NewProductTypes(unitOfWork app.UnitOfWork, types app.ProductTypeRepository, now app.Clock) *ProductTypes {
	return &ProductTypes{unitOfWork: unitOfWork, types: types, now: now}
}

// Create tạo nhóm với mã chưa dùng; trả id mới.
// Lỗi: domain.ErrValidationFailed; authz.ErrForbidden; lỗi của domain.NewProductType; domain.ErrProductTypeCodeTaken.
// ponytail: kiểm mã trước khi ghi; hai lệnh song song cùng mã vẫn có thể vỡ unique (500).
func (handler *ProductTypes) Create(ctx context.Context, input CreateProductTypeInput) (string, error) {
	if err := input.Validate(); err != nil {
		return "", err
	}
	if err := authz.Ensure(ctx, app.PermissionAttributeManage, ""); err != nil {
		return "", err
	}
	productType, err := domain.NewProductType(newID(), input.Code, input.SortOrder, input.Names, input.Attributes, newID)
	if err != nil {
		return "", err
	}
	err = handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		taken, err := handler.types.CodeTaken(ctx, input.Code)
		if err != nil {
			return err
		}
		if taken {
			return domain.ErrProductTypeCodeTaken
		}
		if err := handler.types.Add(ctx, productType); err != nil {
			return err
		}
		return writeEvents(ctx, productType.PullEvents())
	})
	if err != nil {
		return "", err
	}
	return productType.ID(), nil
}

// Update sửa nhóm qua aggregate, không làm hỏng giá trị thuộc tính sản phẩm đang dùng.
// Lỗi: domain.ErrValidationFailed; authz.ErrForbidden; domain.ErrProductTypeNotFound; lỗi của ProductType.Update (gồm
// domain.ErrProductTypeAttributeInUse); domain.ErrVersionConflict.
// ponytail: đọc giá trị đang dùng không khoá bảng sản phẩm; sản phẩm ghi song song có thể lọt (FK attribute vẫn chặn xóa thuộc tính).
func (handler *ProductTypes) Update(ctx context.Context, input UpdateProductTypeInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionAttributeManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		productType, err := handler.types.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		usage, err := handler.types.Usage(ctx, productType.ID())
		if err != nil {
			return err
		}
		if err := productType.Update(input.SortOrder, input.Names, input.Attributes, usage, newID); err != nil {
			return err
		}
		return handler.save(ctx, productType, input.Version)
	})
}

// SetSafety đặt hồ sơ an toàn của nhóm.
// Lỗi: domain.ErrValidationFailed; authz.ErrForbidden; domain.ErrProductTypeNotFound; lỗi của ProductType.SetSafety;
// domain.ErrVersionConflict.
func (handler *ProductTypes) SetSafety(ctx context.Context, input SetProductTypeSafetyInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionAttributeManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		productType, err := handler.types.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		if err := productType.SetSafety(input.RequiresSafetyInfo, input.Warnings); err != nil {
			return err
		}
		return handler.save(ctx, productType, input.Version)
	})
}

// Archive xóa mềm; đã xóa thì thành công, không kiểm phiên bản.
// Lỗi: authz.ErrForbidden; domain.ErrProductTypeNotFound; domain.ErrVersionConflict.
func (handler *ProductTypes) Archive(ctx context.Context, input ArchiveProductTypeInput) error {
	if err := authz.Ensure(ctx, app.PermissionAttributeManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		productType, err := handler.types.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		if productType.ArchivedAt() != nil {
			return nil
		}
		productType.Archive(handler.now())
		return handler.save(ctx, productType, input.Version)
	})
}

func (handler *ProductTypes) save(ctx context.Context, productType *domain.ProductType, version int64) error {
	if productType.Version() != version {
		return domain.ErrVersionConflict
	}
	if err := handler.types.Update(ctx, productType); err != nil {
		return err
	}
	return writeEvents(ctx, productType.PullEvents())
}
