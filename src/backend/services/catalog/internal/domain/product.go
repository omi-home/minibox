package domain

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Giới hạn của Product (khớp CHECK ở services/catalog/database/tables/{product_translation,product_attribute_value,product_variant*,
// product_status_history}.sql). Tên và slug dùng NameMaxLength, SlugMaxLength chung.
const (
	ProductDescriptionMaxLength = 20000
	SeoTitleMaxLength           = 200
	SeoDescriptionMaxLength     = 500
	TextValueMaxLength          = 2000
	MaxVariantImages            = 20
	ImageKeyMaxLength           = 500
	ReasonMaxLength             = 1000
	// MaxPrice là giá bán và mỗi cấu phần chi phí tối đa (VND).
	MaxPrice int64 = 1_000_000_000_000
)

// Trạng thái xuất bản của Product (giá trị cột product.status, BRD BR-CAT-05).
const (
	ProductStatusDraft     = "draft"
	ProductStatusInReview  = "in_review"
	ProductStatusPublished = "published"
	ProductStatusRejected  = "rejected"
	ProductStatusPaused    = "paused"
	ProductStatusArchived  = "archived"
)

// Hành động chuyển trạng thái của Product.Transition. Submit cần quyền gửi duyệt; còn lại là hành động của người duyệt.
const (
	ActionSubmit  = "submit"
	ActionApprove = "approve"
	ActionReject  = "reject"
	ActionPause   = "pause"
	ActionResume  = "resume"
	ActionArchive = "archive"
)

// ReviewActions là hành động của người duyệt (quyền catalog.product.approve).
var ReviewActions = []string{ActionApprove, ActionReject, ActionPause, ActionResume, ActionArchive}

// Chế độ theo dõi tồn của biến thể (giá trị cột product_variant.tracking_mode, BRD BR-CAT-04).
const (
	TrackingSKU    = "sku"
	TrackingLot    = "lot"
	TrackingSerial = "serial"
)

// Phương thức cung cấp của biến thể (giá trị cột product_variant.supply_method, BRD BR-CAT-03).
const (
	SupplyStockOnly     = "stock_only"
	SupplyMadeToOrder   = "made_to_order"
	SupplyStockThenMake = "stock_then_make"
)

var (
	trackingModes = []string{TrackingSKU, TrackingLot, TrackingSerial}
	supplyMethods = []string{SupplyStockOnly, SupplyMadeToOrder, SupplyStockThenMake}
	// skuPattern khớp CHECK của product_variant.sku (sau khi viết hoa).
	skuPattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,63}$`)
	// numberPattern: số thập phân invariant, dấu tuỳ chọn, không mũ.
	numberPattern = regexp.MustCompile(`^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)$`)
)

// productTransitions là bảng chuyển tường minh (spec §5.4): trạng thái hiện tại → hành động → trạng thái mới.
var productTransitions = map[string]map[string]string{
	ProductStatusDraft:     {ActionSubmit: ProductStatusInReview, ActionArchive: ProductStatusArchived},
	ProductStatusRejected:  {ActionSubmit: ProductStatusInReview, ActionArchive: ProductStatusArchived},
	ProductStatusInReview:  {ActionApprove: ProductStatusPublished, ActionReject: ProductStatusRejected},
	ProductStatusPublished: {ActionPause: ProductStatusPaused, ActionArchive: ProductStatusArchived},
	ProductStatusPaused:    {ActionResume: ProductStatusPublished, ActionArchive: ProductStatusArchived},
}

// ProductAggregateType là AggregateType của mọi event của Product.
const ProductAggregateType = "Product"

// VariantChangedAction là Action của event ghi nhận khi biến thể được tạo, sửa dữ liệu riêng hoặc vô hiệu/kích hoạt lại;
// Payload là VariantPayload. App phát thêm sự kiện tích hợp catalog.VariantChanged.v1 từ event này.
const VariantChangedAction = "ProductVariantChanged"

// errProductTypeMismatch là lỗi lập trình: nhóm truyền vào không phải nhóm của sản phẩm.
var errProductTypeMismatch = errors.New("domain: nhóm không khớp sản phẩm")

// ProductText là nội dung dịch của sản phẩm ở một locale; chuỗi rỗng ở Description/SeoTitle/SeoDescription = không có.
type ProductText struct {
	Locale         string `json:"locale"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Slug           string `json:"slug"`
	SeoTitle       string `json:"seoTitle,omitempty"`
	SeoDescription string `json:"seoDescription,omitempty"`
}

// AttributeValueInput là giá trị của một thuộc tính mô tả: một phần tử, trừ multi_select (một hoặc nhiều mã cho phép).
type AttributeValueInput struct {
	Code   string   `json:"code"`
	Values []string `json:"values"`
}

// VariantOption là giá trị chọn cho một thuộc tính tạo biến thể (mã thuộc tính, mã giá trị cho phép).
type VariantOption struct {
	Code  string `json:"code"`
	Value string `json:"value"`
}

// VariantData là dữ liệu riêng sửa được của biến thể. Kích thước/khối lượng nil = chưa có; Images là khoá object trong bucket
// catalog-files theo thứ tự hiển thị.
type VariantData struct {
	TrackingMode string   `json:"trackingMode"`
	SupplyMethod string   `json:"supplyMethod"`
	WeightGrams  *int32   `json:"weightGrams"`
	LengthMm     *int32   `json:"lengthMm"`
	WidthMm      *int32   `json:"widthMm"`
	HeightMm     *int32   `json:"heightMm"`
	Images       []string `json:"images"`
}

// CostEstimate là cấu phần chi phí ước tính của biến thể (VND, mỗi cấu phần 0..MaxPrice); dữ liệu nội bộ, độc lập giá bán.
type CostEstimate struct {
	Material       int64 `json:"material"`
	Machine        int64 `json:"machine"`
	Labor          int64 `json:"labor"`
	Parts          int64 `json:"parts"`
	PostProcessing int64 `json:"postProcessing"`
	Waste          int64 `json:"waste"`
	Packaging      int64 `json:"packaging"`
}

// Total trả tổng ước tính.
func (cost CostEstimate) Total() int64 {
	return cost.Material + cost.Machine + cost.Labor + cost.Parts + cost.PostProcessing + cost.Waste + cost.Packaging
}

func (cost CostEstimate) valid() bool {
	for _, part := range []int64{cost.Material, cost.Machine, cost.Labor, cost.Parts, cost.PostProcessing, cost.Waste, cost.Packaging} {
		if part < 0 || part > MaxPrice {
			return false
		}
	}
	return true
}

// Variant là biến thể của sản phẩm (dòng product_variant, SKU duy nhất toàn hệ thống); Options là tổ hợp (thuộc tính, mã giá
// trị), không đổi sau khi tạo. Price nil = chưa đặt giá; Cost nil = chưa ước tính.
type Variant struct {
	ID      string
	SKU     string
	Options []AttributeUsage
	Data    VariantData
	Active  bool
	Price   *int64
	Cost    *CostEstimate
}

// StatusChange là một lần chuyển trạng thái (dòng product_status_history, chỉ ghi thêm).
type StatusChange struct {
	From      string
	To        string
	Actor     string
	Reason    string
	ChangedAt time.Time
}

// VariantPrice là một lần đặt giá (dòng product_variant_price, chỉ ghi thêm).
type VariantPrice struct {
	VariantID string
	Price     int64
	ChangedBy string
	ChangedAt time.Time
}

// Product là sản phẩm (BRD BR-CAT-01/02): thuộc một nhóm và một danh mục, nhiều bộ sưu tập/thẻ; bản dịch có slug và SEO theo
// locale, slug cũ ở lịch sử; giá trị thuộc tính mô tả; biến thể theo tổ hợp thuộc tính tạo biến thể; trạng thái xuất bản theo
// bảng chuyển; hồ sơ an toàn (ProductSafety). Lịch sử trạng thái/giá chỉ ghi thêm nên aggregate không nạp lại, chỉ giữ dòng
// mới (StatusChanges, PriceChanges) và người gửi duyệt gần nhất để tách người duyệt.
type Product struct {
	id              string
	productTypeID   string
	categoryID      string
	status          string
	version         int64
	translations    []ProductText
	slugHistory     []SlugRedirect
	attributeValues []AttributeUsage
	taxonIDs        []string
	variants        []Variant
	submitter       string
	usage           []LocalizedText
	claims          []SafetyClaim
	statusChanges   []StatusChange
	priceChanges    []VariantPrice
	events
}

// ProductState là trạng thái đã lưu của sản phẩm; chỉ repository ở tầng store dùng để dựng lại (RestoreProduct).
// Submitter là người của lần chuyển sang in_review gần nhất (rỗng = chưa gửi).
type ProductState struct {
	ID              string
	ProductTypeID   string
	CategoryID      string
	Status          string
	Version         int64
	Translations    []ProductText
	SlugHistory     []SlugRedirect
	AttributeValues []AttributeUsage
	TaxonIDs        []string
	Variants        []Variant
	Submitter       string
	Usage           []LocalizedText
	Claims          []SafetyClaim
}

// RestoreProduct dựng lại sản phẩm đã lưu, không kiểm lại bất biến.
func RestoreProduct(state ProductState) *Product {
	return &Product{id: state.ID, productTypeID: state.ProductTypeID, categoryID: state.CategoryID, status: state.Status, version: state.Version,
		translations: state.Translations, slugHistory: state.SlugHistory, attributeValues: state.AttributeValues, taxonIDs: state.TaxonIDs,
		variants: state.Variants, submitter: state.Submitter, usage: state.Usage, claims: state.Claims}
}

// ProductPayload là payload audit của ProductCreated/ProductUpdated.
type ProductPayload struct {
	ProductID     string                `json:"productId"`
	ProductTypeID string                `json:"productTypeId"`
	CategoryID    string                `json:"categoryId"`
	Translations  []ProductText         `json:"translations"`
	Attributes    []AttributeValueInput `json:"attributes"`
}

// ProductTaxaPayload là payload audit của ProductTaxaChanged.
type ProductTaxaPayload struct {
	ProductID string    `json:"productId"`
	TaxonIDs  []string  `json:"taxonIds"`
	ChangedAt time.Time `json:"changedAt"`
}

// VariantPayload là payload audit của ProductVariantChanged (trạng thái đầy đủ của biến thể).
type VariantPayload struct {
	ProductID string           `json:"productId"`
	VariantID string           `json:"variantId"`
	SKU       string           `json:"sku"`
	Options   []AttributeUsage `json:"options"`
	Active    bool             `json:"active"`
	VariantData
}

// VariantPricePayload là payload audit của ProductVariantPriceChanged; OldPrice nil = lần đầu.
type VariantPricePayload struct {
	ProductID string    `json:"productId"`
	VariantID string    `json:"variantId"`
	SKU       string    `json:"sku"`
	OldPrice  *int64    `json:"oldPrice"`
	Price     int64     `json:"price"`
	ChangedBy string    `json:"changedBy"`
	ChangedAt time.Time `json:"changedAt"`
}

// VariantCostPayload là payload audit của ProductVariantCostChanged.
type VariantCostPayload struct {
	ProductID string       `json:"productId"`
	VariantID string       `json:"variantId"`
	Cost      CostEstimate `json:"cost"`
}

// ProductStatusPayload là payload audit của ProductStatusChanged.
type ProductStatusPayload struct {
	ProductID  string    `json:"productId"`
	FromStatus string    `json:"fromStatus"`
	ToStatus   string    `json:"toStatus"`
	Actor      string    `json:"actor"`
	Reason     string    `json:"reason,omitempty"`
	ChangedAt  time.Time `json:"changedAt"`
}

// NewProduct tạo sản phẩm nháp id (UUIDv7 do app sinh) trong nhóm productType và danh mục categoryID (người gọi đã kiểm đang
// hoạt động), ghi nhận ProductCreated. Lỗi: ErrProductTranslationInvalid, ErrProductDefaultTranslationMissing,
// ErrProductAttributeValueInvalid.
func NewProduct(id string, productType *ProductType, categoryID string, texts []ProductText, values []AttributeValueInput, now time.Time) (*Product, error) {
	product := &Product{id: id, status: ProductStatusDraft}
	cleanTexts, cleanValues, err := product.set(productType, categoryID, texts, values, now)
	if err != nil {
		return nil, err
	}
	product.record("ProductCreated", ProductAggregateType, id, ProductPayload{ProductID: id, ProductTypeID: productType.ID(), CategoryID: categoryID,
		Translations: cleanTexts, Attributes: cleanValues})
	return product, nil
}

// Update thay nhóm, danh mục, toàn bộ bản dịch và giá trị thuộc tính (giá trị kiểm theo nhóm mới); slug đổi hoặc locale bị bỏ
// thì slug cũ vào lịch sử. Ghi nhận ProductUpdated. Lỗi (sản phẩm giữ nguyên): như NewProduct, hoặc ErrProductTypeLocked khi
// đổi nhóm lúc đã có biến thể.
func (product *Product) Update(productType *ProductType, categoryID string, texts []ProductText, values []AttributeValueInput, now time.Time) error {
	cleanTexts, cleanValues, err := product.set(productType, categoryID, texts, values, now)
	if err != nil {
		return err
	}
	product.record("ProductUpdated", ProductAggregateType, product.id, ProductPayload{ProductID: product.id, ProductTypeID: productType.ID(),
		CategoryID: categoryID, Translations: cleanTexts, Attributes: cleanValues})
	return nil
}

func (product *Product) set(productType *ProductType, categoryID string, texts []ProductText, values []AttributeValueInput,
	now time.Time) ([]ProductText, []AttributeValueInput, error) {
	if len(product.variants) > 0 && productType.ID() != product.productTypeID {
		return nil, nil, ErrProductTypeLocked
	}
	cleanTexts, err := cleanProductTexts(texts)
	if err != nil {
		return nil, nil, err
	}
	rows, cleanValues, err := cleanAttributeValues(productType, values)
	if err != nil {
		return nil, nil, err
	}
	product.productTypeID, product.categoryID = productType.ID(), categoryID
	for _, old := range product.translations {
		index := slices.IndexFunc(cleanTexts, func(text ProductText) bool { return text.Locale == old.Locale })
		if index < 0 || cleanTexts[index].Slug != old.Slug {
			if !slices.ContainsFunc(product.slugHistory, func(redirect SlugRedirect) bool { return redirect.Locale == old.Locale && redirect.Slug == old.Slug }) {
				product.slugHistory = append(product.slugHistory, SlugRedirect{Locale: old.Locale, Slug: old.Slug, ReplacedAt: now})
			}
		}
	}
	product.translations = cleanTexts
	// Slug hiện hành lấy lại từ lịch sử thì không còn là redirect.
	product.slugHistory = slices.DeleteFunc(product.slugHistory, func(redirect SlugRedirect) bool {
		return slices.ContainsFunc(cleanTexts, func(text ProductText) bool { return text.Locale == redirect.Locale && text.Slug == redirect.Slug })
	})
	product.attributeValues = rows
	return cleanTexts, cleanValues, nil
}

// cleanProductTexts chuẩn hoá bộ bản dịch: locale BCP 47 không lặp, tên trim 1..NameMaxLength, slug đúng dạng tối đa
// SlugMaxLength, mô tả/SEO trim (rỗng = không có) trong giới hạn; bắt buộc có DefaultLocale.
func cleanProductTexts(texts []ProductText) ([]ProductText, error) {
	clean := make([]ProductText, 0, len(texts))
	for _, text := range texts {
		next := ProductText{Locale: text.Locale, Name: strings.TrimSpace(text.Name), Description: strings.TrimSpace(text.Description), Slug: text.Slug,
			SeoTitle: strings.TrimSpace(text.SeoTitle), SeoDescription: strings.TrimSpace(text.SeoDescription)}
		if !IsValidLocale(text.Locale) || !slugPattern.MatchString(text.Slug) || utf8.RuneCountInString(text.Slug) > SlugMaxLength ||
			next.Name == "" || utf8.RuneCountInString(next.Name) > NameMaxLength ||
			utf8.RuneCountInString(next.Description) > ProductDescriptionMaxLength || utf8.RuneCountInString(next.SeoTitle) > SeoTitleMaxLength ||
			utf8.RuneCountInString(next.SeoDescription) > SeoDescriptionMaxLength ||
			slices.ContainsFunc(clean, func(other ProductText) bool { return other.Locale == text.Locale }) {
			return nil, ErrProductTranslationInvalid
		}
		clean = append(clean, next)
	}
	if !slices.ContainsFunc(clean, func(text ProductText) bool { return text.Locale == DefaultLocale }) {
		return nil, ErrProductDefaultTranslationMissing
	}
	return clean, nil
}

// cleanAttributeValues kiểm giá trị thuộc tính mô tả theo nhóm và chuẩn hoá theo kiểu: number dạng invariant bỏ số 0 thừa,
// boolean true/false, select/multi_select là mã giá trị cho phép (mỗi mã một dòng). Trả dòng lưu và bản chuẩn hoá cho audit.
func cleanAttributeValues(productType *ProductType, values []AttributeValueInput) ([]AttributeUsage, []AttributeValueInput, error) {
	attributes := productType.Attributes()
	rows := make([]AttributeUsage, 0, len(values))
	clean := make([]AttributeValueInput, 0, len(values))
	for _, input := range values {
		index := slices.IndexFunc(attributes, func(attribute Attribute) bool { return attribute.Code == input.Code })
		if index < 0 || attributes[index].Variant || slices.ContainsFunc(clean, func(other AttributeValueInput) bool { return other.Code == input.Code }) {
			return nil, nil, ErrProductAttributeValueInvalid
		}
		normalized, ok := normalizeValues(attributes[index], input.Values)
		if !ok {
			return nil, nil, ErrProductAttributeValueInvalid
		}
		for _, value := range normalized {
			rows = append(rows, AttributeUsage{AttributeID: attributes[index].ID, Value: value})
		}
		clean = append(clean, AttributeValueInput{Code: input.Code, Values: normalized})
	}
	return rows, clean, nil
}

func normalizeValues(attribute Attribute, values []string) ([]string, bool) {
	if len(values) == 0 || attribute.DataType != AttributeMultiSelect && len(values) != 1 {
		return nil, false
	}
	value := values[0]
	switch attribute.DataType {
	case AttributeText:
		text := strings.TrimSpace(value)
		return []string{text}, text != "" && utf8.RuneCountInString(text) <= TextValueMaxLength
	case AttributeNumber:
		number, ok := normalizeNumber(value)
		return []string{number}, ok
	case AttributeBoolean:
		return []string{value}, value == "true" || value == "false"
	default:
		codes := uniqueInOrder(values)
		for _, code := range codes {
			if !slices.ContainsFunc(attribute.Values, func(allowed AttributeValue) bool { return allowed.Code == code }) {
				return nil, false
			}
		}
		return codes, true
	}
}

// uniqueInOrder bỏ phần tử trùng, giữ thứ tự xuất hiện đầu tiên.
func uniqueInOrder(items []string) []string {
	unique := make([]string, 0, len(items))
	for _, item := range items {
		if !slices.Contains(unique, item) {
			unique = append(unique, item)
		}
	}
	return unique
}

// normalizeNumber chuẩn hoá số thập phân invariant ("+05.50" → "5.5", "-0" → "0", ".5" → "0.5"); ok = false nếu không phải số.
// ponytail: không giới hạn số chữ số như decimal của bản .NET (28–29); chặn ở độ dài TextValueMaxLength của cột.
func normalizeNumber(value string) (string, bool) {
	if !numberPattern.MatchString(value) || len(value) > TextValueMaxLength {
		return "", false
	}
	negative := strings.HasPrefix(value, "-")
	value = strings.TrimLeft(value, "+-")
	whole, fraction, _ := strings.Cut(value, ".")
	whole, fraction = strings.TrimLeft(whole, "0"), strings.TrimRight(fraction, "0")
	if whole == "" {
		whole = "0"
	}
	number := whole
	if fraction != "" {
		number += "." + fraction
	}
	if negative && number != "0" {
		number = "-" + number
	}
	return number, true
}

// SetTaxa thay trọn bộ sưu tập/thẻ đang gắn (bỏ trùng; người gọi đã kiểm taxon đang hoạt động), ghi nhận ProductTaxaChanged.
func (product *Product) SetTaxa(taxonIDs []string, now time.Time) {
	product.taxonIDs = uniqueInOrder(taxonIDs)
	product.record("ProductTaxaChanged", ProductAggregateType, product.id, ProductTaxaPayload{ProductID: product.id, TaxonIDs: slices.Clone(product.taxonIDs),
		ChangedAt: now})
}

// AddVariant thêm biến thể id (UUIDv7 do app sinh, đang hoạt động) cho tổ hợp được chọn: đúng một giá trị cho phép cho mỗi
// thuộc tính tạo biến thể của productType (nhóm hiện tại; nhóm không có thì tổ hợp rỗng). SKU được trim và viết hoa. Ghi
// nhận ProductVariantChanged, trả biến thể mới. Lỗi: ErrSKUInvalid, ErrSKUTaken (trùng trong sản phẩm; trùng toàn hệ thống do
// app kiểm), ErrVariantOptionsInvalid, ErrVariantDataInvalid, ErrVariantCombinationTaken.
func (product *Product) AddVariant(productType *ProductType, id, sku string, options []VariantOption, data VariantData) (Variant, error) {
	if productType.ID() != product.productTypeID {
		return Variant{}, errProductTypeMismatch
	}
	cleanSKU := strings.ToUpper(strings.TrimSpace(sku))
	if !skuPattern.MatchString(cleanSKU) {
		return Variant{}, ErrSKUInvalid
	}
	if slices.ContainsFunc(product.variants, func(variant Variant) bool { return variant.SKU == cleanSKU }) {
		return Variant{}, ErrSKUTaken
	}
	rows, ok := cleanVariantOptions(productType, options)
	if !ok {
		return Variant{}, ErrVariantOptionsInvalid
	}
	cleanData, ok := cleanVariantData(data)
	if !ok {
		return Variant{}, ErrVariantDataInvalid
	}
	for _, variant := range product.variants {
		if len(variant.Options) == len(rows) && !slices.ContainsFunc(rows, func(row AttributeUsage) bool { return !slices.Contains(variant.Options, row) }) {
			return Variant{}, ErrVariantCombinationTaken
		}
	}
	variant := Variant{ID: id, SKU: cleanSKU, Options: rows, Data: cleanData, Active: true}
	product.variants = append(product.variants, variant)
	product.recordVariant(variant)
	return variant, nil
}

// UpdateVariant thay trọn dữ liệu riêng của biến thể (SKU, tổ hợp không đổi), ghi nhận ProductVariantChanged.
// Lỗi (không đổi gì): ErrVariantNotFound, ErrVariantDataInvalid.
func (product *Product) UpdateVariant(variantID string, data VariantData) error {
	index := product.variantIndex(variantID)
	if index < 0 {
		return ErrVariantNotFound
	}
	cleanData, ok := cleanVariantData(data)
	if !ok {
		return ErrVariantDataInvalid
	}
	product.variants[index].Data = cleanData
	product.recordVariant(product.variants[index])
	return nil
}

// SetVariantActive vô hiệu (không đặt mới, không hiện để chọn) hoặc kích hoạt lại biến thể; idempotent, đổi trạng thái thì
// ghi nhận ProductVariantChanged. Lỗi: ErrVariantNotFound.
func (product *Product) SetVariantActive(variantID string, active bool) error {
	index := product.variantIndex(variantID)
	if index < 0 {
		return ErrVariantNotFound
	}
	if product.variants[index].Active == active {
		return nil
	}
	product.variants[index].Active = active
	product.recordVariant(product.variants[index])
	return nil
}

// SetVariantPrice đặt giá bán (VND, 1..MaxPrice) của biến thể và thêm một dòng lịch sử, ghi nhận ProductVariantPriceChanged;
// changed = false khi cùng giá (không đổi gì). Giá trong đơn là bản chụp lúc đặt nên đổi giá chỉ tác động lần tính sau.
// Lỗi (không đổi gì): ErrPriceInvalid, ErrVariantNotFound.
func (product *Product) SetVariantPrice(variantID string, price int64, changedBy string, now time.Time) (changed bool, err error) {
	if price < 1 || price > MaxPrice {
		return false, ErrPriceInvalid
	}
	index := product.variantIndex(variantID)
	if index < 0 {
		return false, ErrVariantNotFound
	}
	variant := &product.variants[index]
	if variant.Price != nil && *variant.Price == price {
		return false, nil
	}
	oldPrice := variant.Price
	variant.Price = &price
	product.priceChanges = append(product.priceChanges, VariantPrice{VariantID: variantID, Price: price, ChangedBy: changedBy, ChangedAt: now})
	product.record("ProductVariantPriceChanged", ProductAggregateType, product.id, VariantPricePayload{ProductID: product.id, VariantID: variantID,
		SKU: variant.SKU, OldPrice: oldPrice, Price: price, ChangedBy: changedBy, ChangedAt: now})
	return true, nil
}

// SetVariantCost thay trọn cấu phần chi phí ước tính (không đụng giá bán), ghi nhận ProductVariantCostChanged; changed = false
// khi không đổi. Lỗi (không đổi gì): ErrCostInvalid, ErrVariantNotFound.
func (product *Product) SetVariantCost(variantID string, cost CostEstimate) (changed bool, err error) {
	if !cost.valid() {
		return false, ErrCostInvalid
	}
	index := product.variantIndex(variantID)
	if index < 0 {
		return false, ErrVariantNotFound
	}
	variant := &product.variants[index]
	if variant.Cost != nil && *variant.Cost == cost {
		return false, nil
	}
	variant.Cost = &cost
	product.record("ProductVariantCostChanged", ProductAggregateType, product.id, VariantCostPayload{ProductID: product.id, VariantID: variantID, Cost: cost})
	return true, nil
}

// Transition chuyển trạng thái theo bảng chuyển tường minh và thêm một dòng lịch sử, ghi nhận ProductStatusChanged. reason
// (trim, tối đa ReasonMaxLength) bắt buộc với reject/pause; approve/reject phải do người khác người gửi duyệt gần nhất.
// Lỗi (không đổi gì): ErrProductTransitionInvalid, ErrReasonRequired, ErrSameActor.
func (product *Product) Transition(action, actor, reason string, now time.Time) error {
	to, ok := productTransitions[product.status][action]
	if !ok {
		return ErrProductTransitionInvalid
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > ReasonMaxLength || reason == "" && (action == ActionReject || action == ActionPause) {
		return ErrReasonRequired
	}
	if (action == ActionApprove || action == ActionReject) && product.submitter == actor {
		return ErrSameActor
	}
	from := product.status
	product.status = to
	if to == ProductStatusInReview {
		product.submitter = actor
	}
	product.statusChanges = append(product.statusChanges, StatusChange{From: from, To: to, Actor: actor, Reason: reason, ChangedAt: now})
	product.record("ProductStatusChanged", ProductAggregateType, product.id, ProductStatusPayload{ProductID: product.id, FromStatus: from, ToStatus: to,
		Actor: actor, Reason: reason, ChangedAt: now})
	return nil
}

// Allows báo hành động có hợp lệ ở trạng thái hiện tại không (không xét lý do, người làm).
func (product *Product) Allows(action string) bool {
	_, ok := productTransitions[product.status][action]
	return ok
}

// MissingRequiredAttributes trả mã thuộc tính mô tả bắt buộc của productType (nhóm hiện tại) mà sản phẩm chưa có giá trị,
// theo thứ tự trong nhóm; rỗng = đủ.
func (product *Product) MissingRequiredAttributes(productType *ProductType) []string {
	var missing []string
	for _, attribute := range productType.Attributes() {
		if attribute.Required && !attribute.Variant &&
			!slices.ContainsFunc(product.attributeValues, func(value AttributeUsage) bool { return value.AttributeID == attribute.ID }) {
			missing = append(missing, attribute.Code)
		}
	}
	return missing
}

// SubmissionGaps trả các mục còn thiếu để gửi duyệt/xuất bản (BR-CAT-05), mã ổn định: variant_missing, price_missing:{sku},
// media_missing, attribute_missing:{code}, safety_info_missing; biến thể ngừng bán không bị xét. hasMedia = có ít nhất một
// ảnh công khai. Rỗng = đủ.
func (product *Product) SubmissionGaps(productType *ProductType, hasMedia bool) []string {
	gaps := []string{}
	active := 0
	var unpriced []string
	for _, variant := range product.variants {
		if variant.Active {
			active++
			if variant.Price == nil {
				unpriced = append(unpriced, "price_missing:"+variant.SKU)
			}
		}
	}
	if active == 0 {
		gaps = append(gaps, "variant_missing")
	}
	gaps = append(gaps, unpriced...)
	if !hasMedia {
		gaps = append(gaps, "media_missing")
	}
	for _, code := range product.MissingRequiredAttributes(productType) {
		gaps = append(gaps, "attribute_missing:"+code)
	}
	if product.MissingSafetyInfo(productType) {
		gaps = append(gaps, "safety_info_missing")
	}
	return gaps
}

func (product *Product) variantIndex(variantID string) int {
	return slices.IndexFunc(product.variants, func(variant Variant) bool { return variant.ID == variantID })
}

func (product *Product) recordVariant(variant Variant) {
	product.record(VariantChangedAction, ProductAggregateType, product.id, VariantPayload{ProductID: product.id, VariantID: variant.ID, SKU: variant.SKU,
		Options: slices.Clone(variant.Options), Active: variant.Active, VariantData: variant.Data})
}

// cleanVariantOptions kiểm tổ hợp: đúng một giá trị cho phép cho mỗi thuộc tính tạo biến thể, không thừa.
func cleanVariantOptions(productType *ProductType, options []VariantOption) ([]AttributeUsage, bool) {
	var variantAttributes []Attribute
	for _, attribute := range productType.Attributes() {
		if attribute.Variant {
			variantAttributes = append(variantAttributes, attribute)
		}
	}
	if len(options) != len(variantAttributes) {
		return nil, false
	}
	rows := make([]AttributeUsage, 0, len(variantAttributes))
	for _, attribute := range variantAttributes {
		var chosen []VariantOption
		for _, option := range options {
			if option.Code == attribute.Code {
				chosen = append(chosen, option)
			}
		}
		if len(chosen) != 1 || !slices.ContainsFunc(attribute.Values, func(value AttributeValue) bool { return value.Code == chosen[0].Value }) {
			return nil, false
		}
		rows = append(rows, AttributeUsage{AttributeID: attribute.ID, Value: chosen[0].Value})
	}
	return rows, true
}

// cleanVariantData kiểm và chuẩn hoá dữ liệu riêng (ảnh trim, bỏ trùng).
func cleanVariantData(data VariantData) (VariantData, bool) {
	if !slices.Contains(trackingModes, data.TrackingMode) || !slices.Contains(supplyMethods, data.SupplyMethod) || len(data.Images) > MaxVariantImages {
		return VariantData{}, false
	}
	for _, size := range []*int32{data.WeightGrams, data.LengthMm, data.WidthMm, data.HeightMm} {
		if size != nil && *size <= 0 {
			return VariantData{}, false
		}
	}
	images := make([]string, 0, len(data.Images))
	for _, image := range data.Images {
		image = strings.TrimSpace(image)
		if image == "" || utf8.RuneCountInString(image) > ImageKeyMaxLength {
			return VariantData{}, false
		}
		images = append(images, image)
	}
	data.Images = uniqueInOrder(images)
	return data, true
}

// ID trả định danh.
func (product *Product) ID() string { return product.id }

// ProductTypeID trả nhóm sản phẩm.
func (product *Product) ProductTypeID() string { return product.productTypeID }

// CategoryID trả danh mục.
func (product *Product) CategoryID() string { return product.categoryID }

// Status trả trạng thái xuất bản.
func (product *Product) Status() string { return product.status }

// Version trả phiên bản đã lưu (optimistic concurrency); repository tăng khi cập nhật.
func (product *Product) Version() int64 { return product.version }

// Translations trả bản dịch hiện hành (bản sao), luôn có DefaultLocale.
func (product *Product) Translations() []ProductText { return slices.Clone(product.translations) }

// SlugHistory trả slug đã thay (bản sao) để redirect 301 về slug hiện hành.
func (product *Product) SlugHistory() []SlugRedirect { return slices.Clone(product.slugHistory) }

// AttributeValues trả giá trị thuộc tính mô tả đã chuẩn hoá (bản sao; multi_select nhiều dòng cùng thuộc tính).
func (product *Product) AttributeValues() []AttributeUsage {
	return slices.Clone(product.attributeValues)
}

// TaxonIDs trả bộ sưu tập và thẻ đang gắn (bản sao).
func (product *Product) TaxonIDs() []string { return slices.Clone(product.taxonIDs) }

// Variants trả biến thể theo thứ tự tạo (bản sao).
func (product *Product) Variants() []Variant { return slices.Clone(product.variants) }

// StatusChanges trả các lần chuyển trạng thái ghi nhận từ lúc tải (repository thêm vào lịch sử).
func (product *Product) StatusChanges() []StatusChange { return slices.Clone(product.statusChanges) }

// PriceChanges trả các lần đặt giá ghi nhận từ lúc tải (repository thêm vào lịch sử).
func (product *Product) PriceChanges() []VariantPrice { return slices.Clone(product.priceChanges) }
