package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// ProductTypeRepository cài app.ProductTypeRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái: dùng chung an toàn.
type ProductTypeRepository struct{}

// attributeDocument là một thuộc tính trong cột jsonb attributes của GetProductTypeForUpdate/ListAllProductTypes.
type attributeDocument struct {
	ID       string          `json:"id"`
	Code     string          `json:"code"`
	DataType string          `json:"dataType"`
	Unit     *string         `json:"unit"`
	Required bool            `json:"required"`
	Variant  bool            `json:"variant"`
	Labels   []domain.Label  `json:"labels"`
	Values   []valueDocument `json:"values"`
}

type valueDocument struct {
	ID     string         `json:"id"`
	Code   string         `json:"code"`
	Labels []domain.Label `json:"labels"`
}

// productTypeDocuments giải các cột jsonb tên, cảnh báo, bộ thuộc tính của một nhóm.
func productTypeDocuments(namesJSON, warningsJSON, attributesJSON []byte) (names []domain.Label, warnings []domain.LocalizedText, attributes []domain.Attribute, err error) {
	var documents []attributeDocument
	if err := errors.Join(json.Unmarshal(namesJSON, &names), json.Unmarshal(warningsJSON, &warnings), json.Unmarshal(attributesJSON, &documents)); err != nil {
		return nil, nil, nil, fmt.Errorf("store: giải jsonb nhóm sản phẩm: %w", err)
	}
	attributes = make([]domain.Attribute, 0, len(documents))
	for _, document := range documents {
		values := make([]domain.AttributeValue, 0, len(document.Values))
		for _, value := range document.Values {
			values = append(values, domain.AttributeValue{ID: value.ID, Code: value.Code, Labels: value.Labels})
		}
		attributes = append(attributes, domain.Attribute{ID: document.ID, Code: document.Code, DataType: document.DataType, Unit: valueOf(document.Unit),
			Required: document.Required, Variant: document.Variant, Labels: document.Labels, Values: values})
	}
	return names, warnings, attributes, nil
}

// GetForUpdate tải nhóm bằng SELECT … FOR UPDATE kèm tên, bộ thuộc tính, cảnh báo; không có → domain.ErrProductTypeNotFound.
func (ProductTypeRepository) GetForUpdate(ctx context.Context, id string) (*domain.ProductType, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	row, err := queries.GetProductTypeForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrProductTypeNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: tải nhóm sản phẩm: %w", err)
	}
	names, warnings, attributes, err := productTypeDocuments(row.Names, row.Warnings, row.Attributes)
	if err != nil {
		return nil, err
	}
	return domain.RestoreProductType(row.ID, row.Code, row.SortOrder, row.ArchivedAt, row.Version, names, attributes, row.RequiresSafetyInfo, warnings), nil
}

// CodeTaken báo mã nhóm đã được dùng (kể cả nhóm đã xóa).
func (ProductTypeRepository) CodeTaken(ctx context.Context, code string) (bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return false, err
	}
	taken, err := queries.ProductTypeCodeTaken(ctx, code)
	if err != nil {
		return false, fmt.Errorf("store: kiểm mã nhóm sản phẩm: %w", err)
	}
	return taken, nil
}

// Usage đọc các giá trị sản phẩm/biến thể đang dùng thuộc tính của nhóm.
func (ProductTypeRepository) Usage(ctx context.Context, productTypeID string) ([]domain.AttributeUsage, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := queries.ListAttributeUsage(ctx, productTypeID)
	if err != nil {
		return nil, fmt.Errorf("store: đọc giá trị thuộc tính đang dùng: %w", err)
	}
	usage := make([]domain.AttributeUsage, 0, len(rows))
	for _, row := range rows {
		usage = append(usage, domain.AttributeUsage{AttributeID: row.AttributeID, Value: row.Value})
	}
	return usage, nil
}

// Add chèn nhóm mới kèm tên, cảnh báo và bộ thuộc tính.
func (ProductTypeRepository) Add(ctx context.Context, productType *domain.ProductType) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	if err := queries.InsertProductType(ctx, db.InsertProductTypeParams{ID: productType.ID(), Code: productType.Code(), SortOrder: productType.SortOrder(),
		ArchivedAt: productType.ArchivedAt(), Version: productType.Version(), RequiresSafetyInfo: productType.RequiresSafetyInfo()}); err != nil {
		return writeError(err, "product_type_code_key", domain.ErrProductTypeCodeTaken, "thêm nhóm sản phẩm")
	}
	return writeProductTypeChildren(ctx, queries, productType)
}

// Update lưu nhóm khi version trong DB vẫn bằng productType.Version() (tăng version), ghi lại tên, cảnh báo và bộ thuộc
// tính (thuộc tính/giá trị không còn bị xoá, còn lại upsert theo Id); lệch → domain.ErrVersionConflict.
func (ProductTypeRepository) Update(ctx context.Context, productType *domain.ProductType) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	updated, err := queries.UpdateProductType(ctx, db.UpdateProductTypeParams{ID: productType.ID(), SortOrder: productType.SortOrder(),
		ArchivedAt: productType.ArchivedAt(), RequiresSafetyInfo: productType.RequiresSafetyInfo(), Version: productType.Version()})
	if err != nil {
		return fmt.Errorf("store: cập nhật nhóm sản phẩm: %w", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return writeProductTypeChildren(ctx, queries, productType)
}

// writeProductTypeChildren đồng bộ bảng con của nhóm với aggregate: thay hết tên và cảnh báo; xoá thuộc tính/giá trị không còn,
// upsert phần còn lại (thứ tự = vị trí) và thay nhãn của chúng.
func writeProductTypeChildren(ctx context.Context, queries *db.Queries, productType *domain.ProductType) error {
	id := productType.ID()
	if err := queries.DeleteProductTypeTranslations(ctx, id); err != nil {
		return fmt.Errorf("store: xoá tên nhóm sản phẩm: %w", err)
	}
	for _, name := range productType.Names() {
		if err := queries.InsertProductTypeTranslation(ctx, db.InsertProductTypeTranslationParams{ProductTypeID: id, Locale: name.Locale, Name: name.Label}); err != nil {
			return fmt.Errorf("store: ghi tên nhóm sản phẩm: %w", err)
		}
	}
	if err := queries.DeleteProductTypeWarnings(ctx, id); err != nil {
		return fmt.Errorf("store: xoá cảnh báo nhóm sản phẩm: %w", err)
	}
	for _, warning := range productType.Warnings() {
		if err := queries.InsertProductTypeWarning(ctx, db.InsertProductTypeWarningParams{ProductTypeID: id, Locale: warning.Locale, Text: warning.Text}); err != nil {
			return fmt.Errorf("store: ghi cảnh báo nhóm sản phẩm: %w", err)
		}
	}
	attributes := productType.Attributes()
	keep := make([]string, 0, len(attributes))
	for _, attribute := range attributes {
		keep = append(keep, attribute.ID)
	}
	if err := queries.DeleteAttributesExcept(ctx, db.DeleteAttributesExceptParams{ProductTypeID: id, Keep: keep}); err != nil {
		return fmt.Errorf("store: xoá thuộc tính bị bỏ: %w", err)
	}
	for position, attribute := range attributes {
		if err := writeAttribute(ctx, queries, id, int32(position), attribute); err != nil {
			return err
		}
	}
	return nil
}

func writeAttribute(ctx context.Context, queries *db.Queries, productTypeID string, sortOrder int32, attribute domain.Attribute) error {
	if err := queries.UpsertAttribute(ctx, db.UpsertAttributeParams{ID: attribute.ID, ProductTypeID: productTypeID, Code: attribute.Code,
		DataType: attribute.DataType, Unit: nullable(attribute.Unit), Required: attribute.Required, Variant: attribute.Variant, SortOrder: sortOrder}); err != nil {
		return fmt.Errorf("store: ghi thuộc tính: %w", err)
	}
	if err := queries.DeleteAttributeTranslations(ctx, attribute.ID); err != nil {
		return fmt.Errorf("store: xoá nhãn thuộc tính: %w", err)
	}
	for _, label := range attribute.Labels {
		if err := queries.InsertAttributeTranslation(ctx, db.InsertAttributeTranslationParams{AttributeID: attribute.ID, Locale: label.Locale, Label: label.Label}); err != nil {
			return fmt.Errorf("store: ghi nhãn thuộc tính: %w", err)
		}
	}
	keep := make([]string, 0, len(attribute.Values))
	for _, value := range attribute.Values {
		keep = append(keep, value.ID)
	}
	if err := queries.DeleteAttributeValuesExcept(ctx, db.DeleteAttributeValuesExceptParams{AttributeID: attribute.ID, Keep: keep}); err != nil {
		return fmt.Errorf("store: xoá giá trị cho phép bị bỏ: %w", err)
	}
	for position, value := range attribute.Values {
		if err := queries.UpsertAttributeValue(ctx, db.UpsertAttributeValueParams{ID: value.ID, AttributeID: attribute.ID, Code: value.Code,
			SortOrder: int32(position)}); err != nil {
			return fmt.Errorf("store: ghi giá trị cho phép: %w", err)
		}
		if err := queries.DeleteAttributeValueTranslations(ctx, value.ID); err != nil {
			return fmt.Errorf("store: xoá nhãn giá trị cho phép: %w", err)
		}
		for _, label := range value.Labels {
			if err := queries.InsertAttributeValueTranslation(ctx, db.InsertAttributeValueTranslationParams{AttributeValueID: value.ID,
				Locale: label.Locale, Label: label.Label}); err != nil {
				return fmt.Errorf("store: ghi nhãn giá trị cho phép: %w", err)
			}
		}
	}
	return nil
}
