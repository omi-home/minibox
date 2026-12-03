package query

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"minibox/services/catalog/internal/domain"
)

// Giới hạn của truy vấn công khai cho shop.
const (
	SearchDefaultLimit      = 20
	SearchMaxLimit          = 50
	SearchTextMaxLength     = 100
	searchAttributeMaxValue = 2000
	slugMaxLength           = 200
)

// Cách sắp xếp kết quả tìm kiếm; SKU khớp chính xác luôn đứng đầu.
const (
	SortRelevance  = "relevance"
	SortPriceAsc   = "price_asc"
	SortPriceDesc  = "price_desc"
	SortNewest     = "newest"
	SortBestseller = "bestseller"
	SortRating     = "rating"
)

// Loại đối tượng có slug công khai và lịch sử slug (ResolveSlugRedirect).
const (
	SlugKindProduct    = "product"
	SlugKindCategory   = "category"
	SlugKindCollection = domain.TaxonKindCollection
	SlugKindTag        = domain.TaxonKindTag
)

// SearchCriteria là điều kiện tìm; mọi bộ lọc tuỳ chọn (rỗng/nil = không lọc) kết hợp bằng AND.
type SearchCriteria struct {
	// Text là cụm tìm (có/không dấu, hoa/thường); rỗng = chỉ lọc (trang danh mục).
	Text   string
	Locale string
	// Limit là số kết quả tối đa; 0 = SearchDefaultLimit.
	Limit int32
	// CategoryID gồm cả sản phẩm của danh mục con chưa xóa.
	CategoryID string
	// TaxonID là bộ sưu tập/thẻ chứa sản phẩm.
	TaxonID  string
	MinPrice *int64
	MaxPrice *int64
	// AttributeID đi cùng AttributeValue.
	AttributeID    string
	AttributeValue string
	InStock        bool
	NeedsPrint     bool
	HasFile        bool
	// Sort là một trong Sort*; rỗng = SortRelevance.
	Sort string
}

// SearchHit là một biến thể đang bán khớp tìm kiếm. Match: sku, text, suggestion; Score là độ giống tên 0..1.
type SearchHit struct {
	VariantID string  `json:"variantId"`
	ProductID string  `json:"productId"`
	SKU       string  `json:"sku"`
	Name      string  `json:"name"`
	Slug      string  `json:"slug"`
	Match     string  `json:"match"`
	Score     float32 `json:"score"`
	Price     *int64  `json:"price"`
}

// CategoryFacet là số biến thể theo danh mục trong tập kết quả.
type CategoryFacet struct {
	CategoryID string `json:"categoryId"`
	Count      int32  `json:"count"`
}

// AttributeFacet là số biến thể theo giá trị thuộc tính trong tập kết quả.
type AttributeFacet struct {
	AttributeID string `json:"attributeId"`
	Value       string `json:"value"`
	Count       int32  `json:"count"`
}

// FlagFacets là số biến thể thoả từng cờ.
type FlagFacets struct {
	InStock    int32
	NeedsPrint int32
	HasFile    int32
}

// SearchResult là kết quả tìm: hits đã sắp xếp (tối đa Limit) và facet đếm trên đúng tập đã lọc (trước khi cắt).
type SearchResult struct {
	Hits       []SearchHit
	Categories []CategoryFacet
	Attributes []AttributeFacet
	Flags      FlagFacets
}

// LocaleSlug là slug của một đối tượng ở một locale.
type LocaleSlug struct {
	Locale string
	Slug   string
}

// PublicVariant là biến thể đang hoạt động trên trang shop (không khoá ảnh catalog-files, giá vốn, phương thức cung cấp);
// HasFile = có file in 3D gắn với biến thể hoặc cả sản phẩm.
type PublicVariant struct {
	ID      string
	SKU     string
	Options []domain.VariantOption
	Price   *int64
	HasFile bool
}

// PublicOptionValue là giá trị cho phép của thuộc tính tạo biến thể, nhãn theo chuỗi fallback (thiếu hết thì là mã).
type PublicOptionValue struct {
	Code  string
	Label string
}

// PublicSpec là một thông số trên trang shop: thuộc tính mô tả có giá trị, nhãn theo chuỗi fallback (thiếu hết thì là mã); Values
// của select/multi_select là nhãn của giá trị; Unit rỗng = không có.
type PublicSpec struct {
	Code     string
	Label    string
	DataType string
	Unit     string
	Values   []string
}

// PublicOption là thuộc tính tạo biến thể của nhóm (theo thứ tự nhóm), nhãn theo chuỗi fallback (thiếu hết thì là mã).
type PublicOption struct {
	Code   string
	Label  string
	Values []PublicOptionValue
}

// PublicMedia là ảnh công khai với alt chọn theo chuỗi fallback (rỗng = không có).
type PublicMedia struct {
	MediaID   string
	VariantID string
	Alt       string
}

// PublicProduct là chi tiết sản phẩm published cho shop, chỉ trường hiển thị. Text.Locale khác locale yêu cầu là fallback
// (trang đặt noindex); Alternates là slug ở mọi locale có bản dịch.
type PublicProduct struct {
	ID         string
	Text       domain.ProductText
	CategoryID string
	TaxonIDs   []string
	Attributes []domain.AttributeValueInput
	Options    []PublicOption
	Specs      []PublicSpec
	Variants   []PublicVariant
	Media      []PublicMedia
	Alternates []LocaleSlug
}

// PublicSafetyClaim là tuyên bố an toàn trên trang shop (không lộ tệp căn cứ).
type PublicSafetyClaim struct {
	Kind      string
	Statement string
}

// PublicSafety là cảnh báo của nhóm, thông tin sử dụng (rỗng = không có) và tuyên bố theo locale có fallback.
type PublicSafety struct {
	Warning string
	Usage   string
	Claims  []PublicSafetyClaim
}

// StorefrontReader là port đọc cho shop; tầng store cài bằng query sqlc, ngoài transaction.
type StorefrontReader interface {
	LocaleReader
	GalleryReader
	// ProductDetail trả chi tiết sản phẩm (mọi trạng thái).
	ProductDetail(ctx context.Context, id string) (detail ProductAdminDetail, found bool, err error)
	// ProductSafety trả hồ sơ an toàn (mọi trạng thái).
	ProductSafety(ctx context.Context, productID string) (view ProductSafetyAdminView, found bool, err error)
	// ProductFiles trả file số của sản phẩm (rỗng nếu không có).
	ProductFiles(ctx context.Context, productID string) ([]DigitalFileView, error)
	// ListAllProductTypes trả mọi nhóm sản phẩm (kể cả đã xóa) kèm bộ thuộc tính.
	ListAllProductTypes(ctx context.Context) ([]ProductTypeAdminRow, error)
	// PublishedProductBySlug trả id sản phẩm published có slug hiện hành ở một locale thuộc locales.
	PublishedProductBySlug(ctx context.Context, slug string, locales []string) (id string, found bool, err error)
	// IsProductPublished báo sản phẩm có tồn tại và đang published không.
	IsProductPublished(ctx context.Context, id string) (bool, error)
	// RedirectSlugs trả slug hiện hành (thuộc locales) của đối tượng công khai loại kind đổi khỏi slug gần nhất; rỗng nếu slug
	// đang là slug hiện hành của đối tượng công khai cùng loại, không có trong lịch sử, hoặc đối tượng không công khai.
	RedirectSlugs(ctx context.Context, kind, slug string, locales []string) ([]LocaleSlug, error)
	// PublicSlugs trả slug hiện hành ở mọi locale có bản dịch của đối tượng công khai loại kind, sắp theo id rồi locale.
	PublicSlugs(ctx context.Context, kind string) ([]PublicSlug, error)
	// Search tìm trên search_document (đã kiểm và chuẩn hoá criteria).
	Search(ctx context.Context, criteria SearchCriteria) (SearchResult, error)
}

// Storefront là các truy vấn công khai cho shop (không cần đăng nhập): chỉ sản phẩm published, bản dịch theo chuỗi fallback.
type Storefront struct {
	reader StorefrontReader
}

// NewStorefront ghép handler từ port đọc (gọi ở cmd/catalog).
func NewStorefront(reader StorefrontReader) *Storefront { return &Storefront{reader: reader} }

// Validate kiểm điều kiện tìm: cần Text (≤ SearchTextMaxLength ký tự), CategoryID hoặc TaxonID; locale BCP 47; Limit 0..SearchMaxLimit;
// giá không âm và Min ≤ Max; thuộc tính đủ cặp; Sort hợp lệ. Lỗi: domain.ErrValidationFailed.
func (criteria SearchCriteria) Validate() error {
	text := strings.TrimSpace(criteria.Text)
	invalid := utf8.RuneCountInString(criteria.Text) > SearchTextMaxLength || (text == "" && criteria.CategoryID == "" && criteria.TaxonID == "") ||
		len(criteria.Locale) > localeMaxLength || !domain.IsValidLocale(criteria.Locale) ||
		criteria.Limit < 0 || criteria.Limit > SearchMaxLimit ||
		(criteria.MinPrice != nil && *criteria.MinPrice < 0) || (criteria.MaxPrice != nil && *criteria.MaxPrice < 0) ||
		(criteria.MinPrice != nil && criteria.MaxPrice != nil && *criteria.MinPrice > *criteria.MaxPrice) ||
		(criteria.AttributeID == "") != (criteria.AttributeValue == "") || len(criteria.AttributeValue) > searchAttributeMaxValue ||
		(criteria.Sort != "" && !slices.Contains([]string{SortRelevance, SortPriceAsc, SortPriceDesc, SortNewest, SortBestseller, SortRating}, criteria.Sort))
	if invalid {
		return domain.ErrValidationFailed
	}
	return nil
}

// Search tìm biến thể đang bán của sản phẩm published: SKU chính xác trước → tên chứa cụm tìm → gợi ý gần đúng; lọc, sắp xếp,
// facet. Lỗi: domain.ErrValidationFailed (xem SearchCriteria.Validate).
func (handler *Storefront) Search(ctx context.Context, criteria SearchCriteria) (SearchResult, error) {
	if err := criteria.Validate(); err != nil {
		return SearchResult{}, err
	}
	criteria.Text = strings.TrimSpace(criteria.Text)
	if criteria.Limit == 0 {
		criteria.Limit = SearchDefaultLimit
	}
	if criteria.Sort == "" {
		criteria.Sort = SortRelevance
	}
	return handler.reader.Search(ctx, criteria)
}

// Product trả chi tiết sản phẩm published theo slug hiện hành ở một locale thuộc chuỗi fallback của locale.
// Lỗi: domain.ErrValidationFailed (slug/locale sai dạng); domain.ErrProductNotFound (không có hoặc chưa published).
func (handler *Storefront) Product(ctx context.Context, slug, locale string) (PublicProduct, error) {
	if slug == "" || utf8.RuneCountInString(slug) > slugMaxLength {
		return PublicProduct{}, domain.ErrValidationFailed
	}
	chain, err := localeChain(ctx, handler.reader, locale)
	if err != nil {
		return PublicProduct{}, err
	}
	id, found, err := handler.reader.PublishedProductBySlug(ctx, slug, chain)
	if err != nil || !found {
		return PublicProduct{}, notFoundOr(err, domain.ErrProductNotFound)
	}
	detail, found, err := handler.reader.ProductDetail(ctx, id)
	if err != nil || !found {
		return PublicProduct{}, notFoundOr(err, domain.ErrProductNotFound)
	}
	best, ok := pickOne(detail.Translations, func(text domain.ProductText) string { return text.Locale }, chain)
	if !ok {
		return PublicProduct{}, domain.ErrProductNotFound
	}
	gallery, _, err := handler.reader.ProductMedia(ctx, id)
	if err != nil {
		return PublicProduct{}, err
	}
	files, err := handler.reader.ProductFiles(ctx, id)
	if err != nil {
		return PublicProduct{}, err
	}
	// ponytail: đọc mọi nhóm để lấy một nhóm (vài chục dòng); thêm query theo id nếu số nhóm lớn.
	productTypes, err := handler.reader.ListAllProductTypes(ctx)
	if err != nil {
		return PublicProduct{}, err
	}
	product := PublicProduct{ID: detail.ID, Text: best, CategoryID: detail.CategoryID, TaxonIDs: detail.TaxonIDs, Attributes: detail.Attributes,
		Options: []PublicOption{}, Specs: []PublicSpec{}, Variants: []PublicVariant{}, Media: []PublicMedia{}, Alternates: []LocaleSlug{}}
	label := func(labels []domain.Label, code string) string {
		best, ok := pickOne(labels, func(label domain.Label) string { return label.Locale }, chain)
		if !ok {
			return code
		}
		return best.Label
	}
	for _, productType := range productTypes {
		if productType.ID != detail.ProductTypeID {
			continue
		}
		for _, attribute := range productType.Attributes {
			if !attribute.Variant {
				if spec, ok := publicSpec(attribute, detail.Attributes, label); ok {
					product.Specs = append(product.Specs, spec)
				}
				continue
			}
			option := PublicOption{Code: attribute.Code, Label: label(attribute.Labels, attribute.Code), Values: []PublicOptionValue{}}
			for _, value := range attribute.Values {
				option.Values = append(option.Values, PublicOptionValue{Code: value.Code, Label: label(value.Labels, value.Code)})
			}
			product.Options = append(product.Options, option)
		}
	}
	for _, variant := range detail.Variants {
		if variant.Active {
			hasFile := slices.ContainsFunc(files, func(file DigitalFileView) bool { return file.VariantID == "" || file.VariantID == variant.ID })
			product.Variants = append(product.Variants, PublicVariant{ID: variant.ID, SKU: variant.SKU, Options: variant.Options, Price: variant.Price, HasFile: hasFile})
		}
	}
	for _, media := range gallery.Media {
		product.Media = append(product.Media, PublicMedia{MediaID: media.MediaID, VariantID: media.VariantID, Alt: pickText(media.Alt, chain)})
	}
	for _, text := range detail.Translations {
		product.Alternates = append(product.Alternates, LocaleSlug{Locale: text.Locale, Slug: text.Slug})
	}
	return product, nil
}

// publicSpec dựng thông số từ thuộc tính mô tả và giá trị của sản phẩm; ok = false nếu sản phẩm không có giá trị.
func publicSpec(attribute domain.Attribute, values []domain.AttributeValueInput, label func([]domain.Label, string) string) (PublicSpec, bool) {
	index := slices.IndexFunc(values, func(value domain.AttributeValueInput) bool { return value.Code == attribute.Code })
	if index < 0 || len(values[index].Values) == 0 {
		return PublicSpec{}, false
	}
	spec := PublicSpec{Code: attribute.Code, Label: label(attribute.Labels, attribute.Code), DataType: attribute.DataType, Unit: attribute.Unit,
		Values: make([]string, 0, len(values[index].Values))}
	for _, code := range values[index].Values {
		display := code
		if allowed := slices.IndexFunc(attribute.Values, func(value domain.AttributeValue) bool { return value.Code == code }); allowed >= 0 {
			display = label(attribute.Values[allowed].Labels, code)
		}
		spec.Values = append(spec.Values, display)
	}
	return spec, true
}

// Safety trả cảnh báo của nhóm, thông tin sử dụng và tuyên bố an toàn của sản phẩm published theo chuỗi fallback của locale.
// Lỗi: domain.ErrValidationFailed (locale sai dạng); domain.ErrProductNotFound (không có hoặc chưa published).
func (handler *Storefront) Safety(ctx context.Context, productID, locale string) (PublicSafety, error) {
	chain, err := localeChain(ctx, handler.reader, locale)
	if err != nil {
		return PublicSafety{}, err
	}
	published, err := handler.reader.IsProductPublished(ctx, productID)
	if err != nil || !published {
		return PublicSafety{}, notFoundOr(err, domain.ErrProductNotFound)
	}
	safety, found, err := handler.reader.ProductSafety(ctx, productID)
	if err != nil || !found {
		return PublicSafety{}, notFoundOr(err, domain.ErrProductNotFound)
	}
	view := PublicSafety{Warning: pickText(safety.Warnings, chain), Usage: pickText(safety.Usage, chain), Claims: []PublicSafetyClaim{}}
	for _, claim := range safety.Claims {
		view.Claims = append(view.Claims, PublicSafetyClaim{Kind: claim.Kind, Statement: pickText(claim.Statements, chain)})
	}
	return view, nil
}

// ResolveSlugRedirect trả slug hiện hành tốt nhất theo chuỗi fallback của đối tượng công khai từng dùng slug cũ (shop redirect
// 301). Lỗi: domain.ErrValidationFailed (loại/slug/locale sai); domain.ErrProductNotFound, domain.ErrCategoryNotFound,
// domain.ErrTaxonNotFound theo loại khi không có gì để redirect.
func (handler *Storefront) ResolveSlugRedirect(ctx context.Context, kind, slug, locale string) (LocaleSlug, error) {
	notFound := map[string]error{SlugKindProduct: domain.ErrProductNotFound, SlugKindCategory: domain.ErrCategoryNotFound,
		SlugKindCollection: domain.ErrTaxonNotFound, SlugKindTag: domain.ErrTaxonNotFound}[kind]
	if notFound == nil || slug == "" || utf8.RuneCountInString(slug) > slugMaxLength {
		return LocaleSlug{}, domain.ErrValidationFailed
	}
	chain, err := localeChain(ctx, handler.reader, locale)
	if err != nil {
		return LocaleSlug{}, err
	}
	current, err := handler.reader.RedirectSlugs(ctx, kind, slug, chain)
	if err != nil {
		return LocaleSlug{}, err
	}
	best, ok := pickOne(current, func(slug LocaleSlug) string { return slug.Locale }, chain)
	if !ok {
		return LocaleSlug{}, notFound
	}
	return best, nil
}

// PublicSlug là slug hiện hành của đối tượng công khai ID ở một locale.
type PublicSlug struct {
	ID     string
	Locale string
	Slug   string
}

// PublicSlugs trả slug hiện hành ở mọi locale có bản dịch của mọi đối tượng công khai loại kind (sản phẩm published, danh mục và
// taxon chưa xóa) cho sitemap và hreflang của shop. Lỗi: domain.ErrValidationFailed (loại lạ).
func (handler *Storefront) PublicSlugs(ctx context.Context, kind string) ([]PublicSlug, error) {
	if !slices.Contains([]string{SlugKindProduct, SlugKindCategory, SlugKindCollection, SlugKindTag}, kind) {
		return nil, domain.ErrValidationFailed
	}
	return handler.reader.PublicSlugs(ctx, kind)
}

// pickOne chọn phần tử có locale đứng trước nhất trong chain; ok = false nếu không phần tử nào thuộc chain.
func pickOne[Row any](rows []Row, locale func(Row) string, chain []string) (Row, bool) {
	best, ok := domain.PickPerKey(rows, func(Row) string { return "" }, locale, chain)[""]
	return best, ok
}

// pickText chọn nội dung tốt nhất theo chain; rỗng nếu không có.
func pickText(texts []domain.LocalizedText, chain []string) string {
	best, _ := pickOne(texts, func(text domain.LocalizedText) string { return text.Locale }, chain)
	return best.Text
}

// notFoundOr trả err nếu có, ngược lại notFound.
func notFoundOr(err, notFound error) error {
	if err != nil {
		return err
	}
	return notFound
}
