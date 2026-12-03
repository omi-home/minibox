package api

import (
	"context"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"minibox/bff/shop/internal/api/gen"
	"minibox/bff/shop/internal/clients/catalog"
	"minibox/bff/shop/internal/clients/content"
)

// GetProductPage cài GET /api/products/{slug}: chi tiết sản phẩm published của catalog theo locale của trang (như /api/ui), cảnh
// báo an toàn, thông số, nhãn cung cấp với số lượng 1 của từng biến thể và ảnh công khai đã xử lý xong của content (giữ thứ tự bộ ảnh, bỏ
// ảnh chưa ready). Catalog 404 → 404; catalog/content lỗi → ErrServiceUnavailable.
// ponytail: gọi supply từng biến thể tuần tự (vài biến thể/sản phẩm); gọi song song hoặc thêm route supply theo lô nếu đo thấy trễ.
func (server *Server) GetProductPage(ctx context.Context, request gen.GetProductPageRequestObject) (gen.GetProductPageResponseObject, error) {
	locale := pageLocale(request.Params.Locale, server.messages.Locales(ctx))
	found, err := server.catalog.GetPublicProductWithResponse(ctx, request.Slug, &catalog.GetPublicProductParams{Locale: &locale})
	if err != nil {
		return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
	}
	if found.JSON200 == nil {
		return nil, catalogError(found.StatusCode(), found.ApplicationproblemJSONDefault)
	}
	product := found.JSON200
	safety, err := server.catalog.GetPublicProductSafetyWithResponse(ctx, product.Id, &catalog.GetPublicProductSafetyParams{Locale: &locale})
	if err != nil {
		return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
	}
	if safety.JSON200 == nil {
		return nil, catalogError(safety.StatusCode(), safety.ApplicationproblemJSONDefault)
	}
	page := gen.ProductPage{Id: product.Id.String(), Locale: product.Locale, Name: product.Name, Description: product.Description, Slug: product.Slug,
		CategoryId: product.CategoryId.String(), TaxonIds: []string{}, Options: []gen.ProductOption{}, Specs: []gen.ProductSpec{}, Variants: []gen.ProductVariant{},
		Images: []gen.ProductImage{}, Alternates: []gen.LocaleSlug{},
		Safety: gen.ProductSafety{Warning: safety.JSON200.Warning, Usage: safety.JSON200.Usage, Claims: []gen.SafetyClaim{}}}
	for _, taxonID := range product.TaxonIds {
		page.TaxonIds = append(page.TaxonIds, taxonID.String())
	}
	for _, claim := range safety.JSON200.Claims {
		page.Safety.Claims = append(page.Safety.Claims, gen.SafetyClaim{Kind: claim.Kind, Statement: claim.Statement})
	}
	for _, spec := range product.Specs {
		page.Specs = append(page.Specs, gen.ProductSpec{Label: spec.Label, DataType: spec.DataType, Unit: spec.Unit, Values: spec.Values})
	}
	for _, option := range product.Options {
		values := make([]gen.ProductOptionValue, 0, len(option.Values))
		for _, value := range option.Values {
			values = append(values, gen.ProductOptionValue{Code: value.Code, Label: value.Label})
		}
		page.Options = append(page.Options, gen.ProductOption{Code: option.Code, Label: option.Label, Values: values})
	}
	for _, variant := range product.Variants {
		supply, err := server.catalog.GetVariantSupplyWithResponse(ctx, variant.Id, &catalog.GetVariantSupplyParams{})
		if err != nil {
			return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
		}
		if supply.JSON200 == nil {
			return nil, catalogError(supply.StatusCode(), supply.ApplicationproblemJSONDefault)
		}
		options := make(map[string]string, len(variant.Options))
		for _, option := range variant.Options {
			options[option.Code] = option.Value
		}
		page.Variants = append(page.Variants, gen.ProductVariant{Id: variant.Id.String(), Sku: variant.Sku, Options: options, Price: variant.Price,
			HasFile: variant.HasFile, Labels: supply.JSON200.Labels})
	}
	for _, alternate := range product.Alternates {
		page.Alternates = append(page.Alternates, gen.LocaleSlug{Locale: alternate.Locale, Slug: alternate.Slug})
	}
	if page.Images, err = server.productImages(ctx, product.Media); err != nil {
		return nil, err
	}
	return gen.GetProductPage200JSONResponse(page), nil
}

// productImages hỏi content các bản công khai của bộ ảnh (một lần gọi), trả theo thứ tự bộ ảnh, bỏ ảnh chưa ready.
func (server *Server) productImages(ctx context.Context, gallery []catalog.PublicMediaView) ([]gen.ProductImage, error) {
	images := []gen.ProductImage{}
	if len(gallery) == 0 {
		return images, nil
	}
	ids := make([]openapi_types.UUID, 0, len(gallery))
	for _, media := range gallery {
		ids = append(ids, media.MediaId)
	}
	response, err := server.content.ListPublicMediaWithResponse(ctx, &content.ListPublicMediaParams{Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("%w: gọi content: %w", ErrServiceUnavailable, err)
	}
	if response.JSON200 == nil {
		return nil, fmt.Errorf("%w: content /media mã %d", ErrServiceUnavailable, response.StatusCode())
	}
	ready := make(map[openapi_types.UUID]content.PublicMediaView, len(*response.JSON200))
	for _, image := range *response.JSON200 {
		ready[image.Id] = image
	}
	for _, media := range gallery {
		image, ok := ready[media.MediaId]
		if !ok {
			continue
		}
		renditions := make([]gen.ImageRendition, 0, len(image.Renditions))
		for _, rendition := range image.Renditions {
			renditions = append(renditions, gen.ImageRendition{Width: rendition.Width, Format: rendition.Format, Path: rendition.Path})
		}
		var variantID *string
		if media.VariantId != nil {
			id := media.VariantId.String()
			variantID = &id
		}
		images = append(images, gen.ProductImage{VariantId: variantID, Alt: media.Alt, Width: image.Width, Height: image.Height, Renditions: renditions})
	}
	return images, nil
}

// ListCurrencies cài GET /api/currencies: tiền tệ hiển thị đang bật kèm tỷ giá của localization; lỗi → ErrServiceUnavailable.
func (server *Server) ListCurrencies(ctx context.Context, _ gen.ListCurrenciesRequestObject) (gen.ListCurrenciesResponseObject, error) {
	response, err := server.localization.ListCurrenciesWithResponse(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: gọi localization: %w", ErrServiceUnavailable, err)
	}
	if response.JSON200 == nil {
		return nil, fmt.Errorf("%w: localization /currencies mã %d", ErrServiceUnavailable, response.StatusCode())
	}
	currencies := make(gen.ListCurrencies200JSONResponse, 0, len(*response.JSON200))
	for _, currency := range *response.JSON200 {
		currencies = append(currencies, gen.Currency{Code: currency.Code, Name: currency.Name, Symbol: currency.Symbol, MinorUnit: currency.MinorUnit,
			VndPerUnit: currency.VndPerUnit})
	}
	return currencies, nil
}
