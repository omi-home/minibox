package command

import (
	"context"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// AddVariantInput là dữ liệu thêm biến thể: SKU, tổ hợp (một giá trị cho mỗi thuộc tính tạo biến thể), dữ liệu riêng.
type AddVariantInput struct {
	ProductID string
	SKU       string
	Options   []domain.VariantOption
	Data      domain.VariantData
	Version   int64
}

// Validate kiểm tối đa MaxAttributes giá trị trong tổ hợp; sai trả domain.ErrValidationFailed.
func (input AddVariantInput) Validate() error {
	if len(input.Options) > MaxAttributes {
		return domain.ErrValidationFailed
	}
	return nil
}

// UpdateVariantInput là dữ liệu riêng mới của biến thể (thay trọn).
type UpdateVariantInput struct {
	ProductID string
	VariantID string
	Data      domain.VariantData
	Version   int64
}

// SetVariantActiveInput vô hiệu (Active false) hoặc kích hoạt lại biến thể.
type SetVariantActiveInput struct {
	ProductID string
	VariantID string
	Active    bool
	Version   int64
}

// SetVariantPriceInput là giá bán mới (VND) của biến thể.
type SetVariantPriceInput struct {
	ProductID string
	VariantID string
	Price     int64
	Version   int64
}

// SetVariantCostInput là cấu phần chi phí ước tính mới của biến thể (thay trọn).
type SetVariantCostInput struct {
	ProductID string
	VariantID string
	Cost      domain.CostEstimate
	Version   int64
}

// AddVariant thêm biến thể với SKU chưa dùng toàn hệ thống; trả id mới. Lỗi: domain.ErrValidationFailed; authz.ErrForbidden;
// domain.ErrProductNotFound; lỗi của Product.AddVariant; domain.ErrSKUTaken; domain.ErrVersionConflict.
func (handler *Products) AddVariant(ctx context.Context, input AddVariantInput) (string, error) {
	if err := input.Validate(); err != nil {
		return "", err
	}
	if err := authz.Ensure(ctx, app.PermissionProductManage, ""); err != nil {
		return "", err
	}
	var id string
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, input.ProductID)
		if err != nil {
			return err
		}
		productType, err := handler.types.GetForUpdate(ctx, product.ProductTypeID())
		if err != nil {
			return err
		}
		variant, err := product.AddVariant(productType, newID(), input.SKU, input.Options, input.Data)
		if err != nil {
			return err
		}
		taken, err := handler.products.SKUTaken(ctx, variant.ID, variant.SKU)
		if err != nil {
			return err
		}
		if taken {
			return domain.ErrSKUTaken
		}
		id = variant.ID
		return handler.save(ctx, product, input.Version)
	})
	return id, err
}

// UpdateVariant thay dữ liệu riêng của biến thể. Lỗi: authz.ErrForbidden; domain.ErrProductNotFound; lỗi của
// Product.UpdateVariant; domain.ErrVersionConflict.
func (handler *Products) UpdateVariant(ctx context.Context, input UpdateVariantInput) error {
	return handler.change(ctx, app.PermissionProductManage, input.ProductID, input.Version, func(product *domain.Product) (bool, error) {
		return true, product.UpdateVariant(input.VariantID, input.Data)
	})
}

// SetVariantActive vô hiệu hoặc kích hoạt lại biến thể. Lỗi: authz.ErrForbidden; domain.ErrProductNotFound;
// domain.ErrVariantNotFound; domain.ErrVersionConflict.
func (handler *Products) SetVariantActive(ctx context.Context, input SetVariantActiveInput) error {
	return handler.change(ctx, app.PermissionProductManage, input.ProductID, input.Version, func(product *domain.Product) (bool, error) {
		return true, product.SetVariantActive(input.VariantID, input.Active)
	})
}

// SetVariantPrice đặt giá bán (người đổi = người gọi); cùng giá thì thành công, không ghi, không kiểm phiên bản. Sản phẩm
// đang bán thì ghi vào bản sửa chờ duyệt. Lỗi: authz.ErrForbidden (cần app.PermissionPriceWrite); domain.ErrProductNotFound;
// lỗi của Product.SetVariantPrice/ProductRevision.StagePrice; domain.ErrVersionConflict.
func (handler *Products) SetVariantPrice(ctx context.Context, input SetVariantPriceInput) error {
	if err := authz.Ensure(ctx, app.PermissionPriceWrite, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, input.ProductID)
		if err != nil {
			return err
		}
		if product.Status() == domain.ProductStatusPublished {
			return handler.stage(ctx, product, func(revision *domain.ProductRevision) error {
				return revision.StagePrice(product, input.VariantID, input.Price)
			})
		}
		changed, err := product.SetVariantPrice(input.VariantID, input.Price, actor(ctx), handler.now())
		if err != nil || !changed {
			return err
		}
		return handler.save(ctx, product, input.Version)
	})
}

// SetVariantCost thay cấu phần chi phí (không đổi giá bán); không đổi thì thành công, không ghi, không kiểm phiên bản.
// Lỗi: authz.ErrForbidden (cần app.PermissionPriceWrite); domain.ErrProductNotFound; lỗi của Product.SetVariantCost;
// domain.ErrVersionConflict.
func (handler *Products) SetVariantCost(ctx context.Context, input SetVariantCostInput) error {
	return handler.change(ctx, app.PermissionPriceWrite, input.ProductID, input.Version, func(product *domain.Product) (bool, error) {
		return product.SetVariantCost(input.VariantID, input.Cost)
	})
}

// change chạy apply trên sản phẩm đã khoá rồi lưu khi apply báo có đổi.
func (handler *Products) change(ctx context.Context, permission, productID string, version int64, apply func(*domain.Product) (bool, error)) error {
	if err := authz.Ensure(ctx, permission, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, productID)
		if err != nil {
			return err
		}
		changed, err := apply(product)
		if err != nil || !changed {
			return err
		}
		return handler.save(ctx, product, version)
	})
}
