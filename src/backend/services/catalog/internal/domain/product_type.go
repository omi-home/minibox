package domain

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Giới hạn của ProductType (khớp CHECK ở services/catalog/database/tables/{product_type,attribute,*_translation,product_type_warning}.sql).
const (
	CodeMaxLength    = 50
	LabelMaxLength   = 200
	UnitMaxLength    = 20
	WarningMaxLength = 2000
)

// Kiểu dữ liệu của thuộc tính (giá trị cột attribute.data_type).
const (
	AttributeText        = "text"
	AttributeNumber      = "number"
	AttributeBoolean     = "boolean"
	AttributeSelect      = "select"
	AttributeMultiSelect = "multi_select"
)

// AttributeTypes là mọi kiểu thuộc tính hợp lệ.
var AttributeTypes = []string{AttributeText, AttributeNumber, AttributeBoolean, AttributeSelect, AttributeMultiSelect}

// hasValues báo kiểu dùng danh sách giá trị cho phép.
func hasValues(dataType string) bool {
	return dataType == AttributeSelect || dataType == AttributeMultiSelect
}

// ProductTypeAggregateType là AggregateType của mọi event của ProductType.
const ProductTypeAggregateType = "ProductType"

// Label là nhãn ở một locale.
type Label struct {
	Locale string `json:"locale"`
	Label  string `json:"label"`
}

// AttributeValueSpec là giá trị cho phép của thuộc tính select/multi_select (đầu vào): mã ổn định trong thuộc tính, nhãn
// bắt buộc có DefaultLocale.
type AttributeValueSpec struct {
	Code   string  `json:"code"`
	Labels []Label `json:"labels"`
}

// AttributeSpec là định nghĩa một thuộc tính của nhóm (đầu vào). Unit chỉ cho number (rỗng = không có); Variant = tạo biến
// thể (chỉ select); Values theo thứ tự hiển thị, chỉ cho select/multi_select.
type AttributeSpec struct {
	Code     string               `json:"code"`
	DataType string               `json:"dataType"`
	Unit     string               `json:"unit,omitempty"`
	Required bool                 `json:"required"`
	Variant  bool                 `json:"variant"`
	Labels   []Label              `json:"labels"`
	Values   []AttributeValueSpec `json:"values"`
}

// AttributeUsage là một giá trị sản phẩm/biến thể đang dùng thuộc tính (mã giá trị với select/multi_select).
type AttributeUsage struct {
	AttributeID string
	Value       string
}

// Attribute là thuộc tính đã lưu của nhóm (dòng attribute): Id giữ nguyên khi sửa nhóm vì sản phẩm/biến thể tham chiếu Id.
// Thứ tự là vị trí trong ProductType.Attributes.
type Attribute struct {
	ID       string
	Code     string
	DataType string
	Unit     string
	Required bool
	Variant  bool
	Labels   []Label
	Values   []AttributeValue
}

// AttributeValue là giá trị cho phép đã lưu (dòng attribute_value); thứ tự là vị trí trong Attribute.Values.
type AttributeValue struct {
	ID     string
	Code   string
	Labels []Label
}

// ProductType là nhóm sản phẩm (đèn, chậu…) và bộ thuộc tính của nó (BR-CAT-01/02): bảng product_type, attribute,
// attribute_value và các bảng *_translation; hồ sơ an toàn (requires_safety_info, product_type_warning). Thuộc tính và giá
// trị khớp theo mã khi sửa nên giữ Id. Kết thúc bằng xóa mềm.
type ProductType struct {
	id                 string
	code               string
	sortOrder          int32
	archivedAt         *time.Time
	version            int64
	names              []Label
	attributes         []Attribute
	requiresSafetyInfo bool
	warnings           []LocalizedText
	events
}

// ProductTypePayload là payload audit của ProductTypeCreated/ProductTypeUpdated.
type ProductTypePayload struct {
	ProductTypeID string          `json:"productTypeId"`
	Code          string          `json:"code,omitempty"`
	SortOrder     int32           `json:"sortOrder"`
	Names         []Label         `json:"names"`
	Attributes    []AttributeSpec `json:"attributes"`
}

// ProductTypeSafetyPayload là payload audit của ProductTypeSafetyChanged.
type ProductTypeSafetyPayload struct {
	ProductTypeID      string          `json:"productTypeId"`
	RequiresSafetyInfo bool            `json:"requiresSafetyInfo"`
	Warnings           []LocalizedText `json:"warnings"`
}

// NewProductType tạo nhóm id (UUIDv7 do app sinh) kèm bộ thuộc tính, ghi nhận ProductTypeCreated. newID sinh Id cho thuộc
// tính/giá trị. Lỗi: ErrProductTypeCodeInvalid và lỗi kiểm tên/thuộc tính như Update.
func NewProductType(id, code string, sortOrder int32, names []Label, attributes []AttributeSpec, newID func() string) (*ProductType, error) {
	if !isCode(code) {
		return nil, ErrProductTypeCodeInvalid
	}
	productType := &ProductType{id: id, code: code}
	cleanNames, cleanAttributes, err := productType.set(sortOrder, names, attributes, newID)
	if err != nil {
		return nil, err
	}
	productType.record("ProductTypeCreated", ProductTypeAggregateType, id,
		ProductTypePayload{ProductTypeID: id, Code: code, SortOrder: sortOrder, Names: cleanNames, Attributes: cleanAttributes})
	return productType, nil
}

// RestoreProductType dựng lại nhóm đã lưu; chỉ repository ở tầng store dùng, không kiểm lại bất biến.
func RestoreProductType(id, code string, sortOrder int32, archivedAt *time.Time, version int64, names []Label, attributes []Attribute,
	requiresSafetyInfo bool, warnings []LocalizedText) *ProductType {
	return &ProductType{id: id, code: code, sortOrder: sortOrder, archivedAt: archivedAt, version: version, names: names,
		attributes: attributes, requiresSafetyInfo: requiresSafetyInfo, warnings: warnings}
}

// Update thay thứ tự, tên và toàn bộ bộ thuộc tính (khớp theo mã: giữ Id, thêm mới, bỏ cái không còn; thứ tự theo danh sách
// gửi lên), ghi nhận ProductTypeUpdated. inUse là giá trị sản phẩm/biến thể đang dùng thuộc tính của nhóm: thuộc tính đang
// dùng không được bỏ, đổi kiểu hay đổi cờ tạo biến thể; giá trị cho phép đang dùng không được bỏ.
// Lỗi (nhóm giữ nguyên): ErrProductTypeArchived, ErrProductTypeAttributeInUse, ErrProductTypeTranslationInvalid,
// ErrProductTypeDefaultTranslationMissing, ErrProductTypeAttributeInvalid, ErrProductTypeVariantRequiresSelect.
// ponytail: thêm thuộc tính tạo biến thể mới vào nhóm đã có biến thể thì biến thể cũ thiếu giá trị đó; chặn khi cần.
func (productType *ProductType) Update(sortOrder int32, names []Label, attributes []AttributeSpec, inUse []AttributeUsage, newID func() string) error {
	if productType.archivedAt != nil {
		return ErrProductTypeArchived
	}
	for _, used := range inUse {
		current := slices.IndexFunc(productType.attributes, func(attribute Attribute) bool { return attribute.ID == used.AttributeID })
		if current < 0 {
			continue
		}
		attribute := productType.attributes[current]
		next := slices.IndexFunc(attributes, func(spec AttributeSpec) bool { return spec.Code == attribute.Code })
		if next < 0 || attributes[next].DataType != attribute.DataType || attributes[next].Variant != attribute.Variant ||
			hasValues(attribute.DataType) && !slices.ContainsFunc(attributes[next].Values, func(value AttributeValueSpec) bool { return value.Code == used.Value }) {
			return ErrProductTypeAttributeInUse
		}
	}
	cleanNames, cleanAttributes, err := productType.set(sortOrder, names, attributes, newID)
	if err != nil {
		return err
	}
	productType.record("ProductTypeUpdated", ProductTypeAggregateType, productType.id,
		ProductTypePayload{ProductTypeID: productType.id, SortOrder: sortOrder, Names: cleanNames, Attributes: cleanAttributes})
	return nil
}

// Archive xóa mềm, ghi nhận ProductTypeArchived; đã xóa thì không làm gì (idempotent).
func (productType *ProductType) Archive(now time.Time) {
	if productType.archivedAt != nil {
		return
	}
	productType.archivedAt = &now
	productType.record("ProductTypeArchived", ProductTypeAggregateType, productType.id, ArchivedPayload{ID: productType.id, ArchivedAt: now})
}

// SetSafety đặt cờ bắt buộc thông tin sử dụng/an toàn (BRD §4.3) và cảnh báo chung theo locale (thay hết bộ cũ; có
// DefaultLocale nếu không rỗng, mỗi bản 1..WarningMaxLength ký tự), ghi nhận ProductTypeSafetyChanged.
// Lỗi (nhóm giữ nguyên): ErrProductTypeArchived, ErrProductTypeWarningInvalid.
func (productType *ProductType) SetSafety(requiresSafetyInfo bool, warnings []LocalizedText) error {
	if productType.archivedAt != nil {
		return ErrProductTypeArchived
	}
	clean, ok := cleanLocalizedTexts(warnings, WarningMaxLength)
	if !ok {
		return ErrProductTypeWarningInvalid
	}
	productType.requiresSafetyInfo, productType.warnings = requiresSafetyInfo, clean
	productType.record("ProductTypeSafetyChanged", ProductTypeAggregateType, productType.id,
		ProductTypeSafetyPayload{ProductTypeID: productType.id, RequiresSafetyInfo: requiresSafetyInfo, Warnings: clean})
	return nil
}

// set kiểm rồi áp thứ tự, tên và bộ thuộc tính; lỗi thì không đổi gì.
func (productType *ProductType) set(sortOrder int32, names []Label, attributes []AttributeSpec, newID func() string) ([]Label, []AttributeSpec, error) {
	cleanNames, ok := cleanLabels(names)
	if !ok {
		return nil, nil, ErrProductTypeTranslationInvalid
	}
	if !slices.ContainsFunc(cleanNames, func(name Label) bool { return name.Locale == DefaultLocale }) {
		return nil, nil, ErrProductTypeDefaultTranslationMissing
	}
	cleanAttributes, err := cleanAttributeSpecs(attributes)
	if err != nil {
		return nil, nil, err
	}
	next := make([]Attribute, 0, len(cleanAttributes))
	for _, spec := range cleanAttributes {
		var attribute Attribute
		if index := slices.IndexFunc(productType.attributes, func(current Attribute) bool { return current.Code == spec.Code }); index >= 0 {
			attribute = productType.attributes[index]
		} else {
			attribute = Attribute{ID: newID(), Code: spec.Code}
		}
		values := make([]AttributeValue, 0, len(spec.Values))
		for _, valueSpec := range spec.Values {
			value := AttributeValue{Code: valueSpec.Code, Labels: valueSpec.Labels}
			if index := slices.IndexFunc(attribute.Values, func(current AttributeValue) bool { return current.Code == valueSpec.Code }); index >= 0 {
				value.ID = attribute.Values[index].ID
			} else {
				value.ID = newID()
			}
			values = append(values, value)
		}
		attribute.DataType, attribute.Unit, attribute.Required, attribute.Variant = spec.DataType, spec.Unit, spec.Required, spec.Variant
		attribute.Labels, attribute.Values = spec.Labels, values
		next = append(next, attribute)
	}
	productType.sortOrder, productType.names, productType.attributes = sortOrder, cleanNames, next
	return cleanNames, cleanAttributes, nil
}

// cleanAttributeSpecs chuẩn hoá bộ thuộc tính (xem lỗi ở Update).
func cleanAttributeSpecs(attributes []AttributeSpec) ([]AttributeSpec, error) {
	clean := make([]AttributeSpec, 0, len(attributes))
	for _, attribute := range attributes {
		if !isCode(attribute.Code) || !slices.Contains(AttributeTypes, attribute.DataType) ||
			slices.ContainsFunc(clean, func(other AttributeSpec) bool { return other.Code == attribute.Code }) {
			return nil, ErrProductTypeAttributeInvalid
		}
		unit := strings.TrimSpace(attribute.Unit)
		if unit != "" && (attribute.DataType != AttributeNumber || utf8.RuneCountInString(unit) > UnitMaxLength) {
			return nil, ErrProductTypeAttributeInvalid
		}
		labels, ok := cleanLabels(attribute.Labels)
		if !ok {
			return nil, ErrProductTypeAttributeInvalid
		}
		values := make([]AttributeValueSpec, 0, len(attribute.Values))
		for _, value := range attribute.Values {
			valueLabels, ok := cleanLabels(value.Labels)
			if !ok || !isCode(value.Code) || slices.ContainsFunc(values, func(other AttributeValueSpec) bool { return other.Code == value.Code }) {
				return nil, ErrProductTypeAttributeInvalid
			}
			values = append(values, AttributeValueSpec{Code: value.Code, Labels: valueLabels})
		}
		if hasValues(attribute.DataType) != (len(values) > 0) {
			return nil, ErrProductTypeAttributeInvalid
		}
		if attribute.Variant && attribute.DataType != AttributeSelect {
			return nil, ErrProductTypeVariantRequiresSelect
		}
		if !hasDefault(labels) || slices.ContainsFunc(values, func(value AttributeValueSpec) bool { return !hasDefault(value.Labels) }) {
			return nil, ErrProductTypeDefaultTranslationMissing
		}
		clean = append(clean, AttributeSpec{Code: attribute.Code, DataType: attribute.DataType, Unit: unit, Required: attribute.Required,
			Variant: attribute.Variant, Labels: labels, Values: values})
	}
	return clean, nil
}

// cleanLabels chuẩn hoá nhãn: locale BCP 47 không lặp, nhãn trim 1..LabelMaxLength ký tự. ok = false nếu sai.
func cleanLabels(labels []Label) (clean []Label, ok bool) {
	clean = make([]Label, 0, len(labels))
	for _, label := range labels {
		text := strings.TrimSpace(label.Label)
		if !IsValidLocale(label.Locale) || text == "" || utf8.RuneCountInString(text) > LabelMaxLength ||
			slices.ContainsFunc(clean, func(other Label) bool { return other.Locale == label.Locale }) {
			return nil, false
		}
		clean = append(clean, Label{Locale: label.Locale, Label: text})
	}
	return clean, true
}

func hasDefault(labels []Label) bool {
	return slices.ContainsFunc(labels, func(label Label) bool { return label.Locale == DefaultLocale })
}

func isCode(code string) bool { return len(code) <= CodeMaxLength && codePattern.MatchString(code) }

// ID trả định danh.
func (productType *ProductType) ID() string { return productType.id }

// Code trả mã nhóm, duy nhất, không đổi sau khi tạo.
func (productType *ProductType) Code() string { return productType.code }

// SortOrder trả thứ tự hiển thị (nhỏ trước).
func (productType *ProductType) SortOrder() int32 { return productType.sortOrder }

// ArchivedAt trả thời điểm xóa mềm; nil = đang hoạt động.
func (productType *ProductType) ArchivedAt() *time.Time { return productType.archivedAt }

// Version trả phiên bản đã lưu (optimistic concurrency); repository tăng khi cập nhật.
func (productType *ProductType) Version() int64 { return productType.version }

// Names trả tên theo locale (bản sao), luôn có DefaultLocale.
func (productType *ProductType) Names() []Label { return slices.Clone(productType.names) }

// Attributes trả bộ thuộc tính theo thứ tự hiển thị (bản sao sâu).
func (productType *ProductType) Attributes() []Attribute {
	attributes := slices.Clone(productType.attributes)
	for i := range attributes {
		attributes[i].Labels = slices.Clone(attributes[i].Labels)
		attributes[i].Values = slices.Clone(attributes[i].Values)
	}
	return attributes
}

// RequiresSafetyInfo báo sản phẩm thuộc nhóm bắt buộc có thông tin sử dụng/an toàn trước khi gửi duyệt.
func (productType *ProductType) RequiresSafetyInfo() bool { return productType.requiresSafetyInfo }

// Warnings trả cảnh báo an toàn chung theo locale (bản sao); rỗng = không có.
func (productType *ProductType) Warnings() []LocalizedText { return slices.Clone(productType.warnings) }
