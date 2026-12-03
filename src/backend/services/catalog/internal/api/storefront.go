package api

import (
	"context"

	"github.com/google/uuid"

	"minibox/services/catalog/internal/api/gen"
	"minibox/services/catalog/internal/app/query"
)

// ---- Truy vấn công khai cho shop ----

// searchCriteria đổi tham số tìm của request sang app (vắng = không lọc).
func searchCriteria(params gen.SearchCatalogParams) query.SearchCriteria {
	criteria := query.SearchCriteria{Text: valueOf(params.Q), Locale: localeOrDefault(params.Locale), CategoryID: idOf(params.CategoryId),
		TaxonID: idOf(params.TaxonId), MinPrice: params.MinPrice, MaxPrice: params.MaxPrice, AttributeID: idOf(params.AttributeId), AttributeValue: valueOf(params.AttributeValue),
		InStock: params.InStock != nil && *params.InStock, NeedsPrint: params.NeedsPrint != nil && *params.NeedsPrint,
		HasFile: params.HasFile != nil && *params.HasFile}
	if params.Limit != nil {
		criteria.Limit = *params.Limit
	}
	if params.Sort != nil {
		criteria.Sort = string(*params.Sort)
	}
	return criteria
}

// SearchCatalog cài GET /search.
func (server *Server) SearchCatalog(ctx context.Context, request gen.SearchCatalogRequestObject) (gen.SearchCatalogResponseObject, error) {
	result, err := server.handlers.StorefrontQueries.Search(ctx, searchCriteria(request.Params))
	if err != nil {
		return nil, err
	}
	response := make(gen.SearchCatalog200JSONResponse, 0, len(result.Hits))
	for _, hit := range result.Hits {
		variantID, err := parseID(hit.VariantID)
		if err != nil {
			return nil, err
		}
		productID, err := parseID(hit.ProductID)
		if err != nil {
			return nil, err
		}
		response = append(response, gen.SearchHit{VariantId: variantID, ProductId: productID, Sku: hit.SKU, Name: hit.Name, Slug: hit.Slug, Match: hit.Match,
			Score: hit.Score, Price: hit.Price})
	}
	return response, nil
}

// SearchCatalogFacets cài GET /search/facets (cùng tham số với /search).
func (server *Server) SearchCatalogFacets(ctx context.Context, request gen.SearchCatalogFacetsRequestObject) (gen.SearchCatalogFacetsResponseObject, error) {
	params := request.Params
	result, err := server.handlers.StorefrontQueries.Search(ctx, searchCriteria(gen.SearchCatalogParams{Q: params.Q, Locale: params.Locale,
		Limit: params.Limit, CategoryId: params.CategoryId, TaxonId: params.TaxonId, MinPrice: params.MinPrice, MaxPrice: params.MaxPrice, AttributeId: params.AttributeId,
		AttributeValue: params.AttributeValue, InStock: params.InStock, NeedsPrint: params.NeedsPrint, HasFile: params.HasFile,
		Sort: (*gen.SearchCatalogParamsSort)(params.Sort)}))
	if err != nil {
		return nil, err
	}
	response := gen.SearchCatalogFacets200JSONResponse{Categories: make([]gen.CategoryFacet, 0, len(result.Categories)),
		Attributes: make([]gen.AttributeFacet, 0, len(result.Attributes)),
		Flags:      gen.FlagFacets{InStock: result.Flags.InStock, NeedsPrint: result.Flags.NeedsPrint, HasFile: result.Flags.HasFile}}
	for _, facet := range result.Categories {
		id, err := parseID(facet.CategoryID)
		if err != nil {
			return nil, err
		}
		response.Categories = append(response.Categories, gen.CategoryFacet{CategoryId: id, Count: facet.Count})
	}
	for _, facet := range result.Attributes {
		id, err := parseID(facet.AttributeID)
		if err != nil {
			return nil, err
		}
		response.Attributes = append(response.Attributes, gen.AttributeFacet{AttributeId: id, Value: facet.Value, Count: facet.Count})
	}
	return response, nil
}

// GetPublicProduct cài GET /products/{slug}.
func (server *Server) GetPublicProduct(ctx context.Context, request gen.GetPublicProductRequestObject) (gen.GetPublicProductResponseObject, error) {
	product, err := server.handlers.StorefrontQueries.Product(ctx, request.Slug, localeOrDefault(request.Params.Locale))
	if err != nil {
		return nil, err
	}
	id, err := parseID(product.ID)
	if err != nil {
		return nil, err
	}
	categoryID, err := parseID(product.CategoryID)
	if err != nil {
		return nil, err
	}
	response := gen.GetPublicProduct200JSONResponse{Id: id, Locale: product.Text.Locale, Name: product.Text.Name, Description: optional(product.Text.Description),
		Slug: product.Text.Slug, SeoTitle: optional(product.Text.SeoTitle), SeoDescription: optional(product.Text.SeoDescription), CategoryId: categoryID,
		TaxonIds: []uuid.UUID{}, Attributes: []gen.ProductAttributeDto{}, Options: []gen.PublicOptionView{}, Specs: []gen.PublicSpecView{}, Variants: []gen.PublicVariantView{},
		Media: []gen.PublicMediaView{}, Alternates: []gen.LocaleSlug{}}
	for _, spec := range product.Specs {
		response.Specs = append(response.Specs, gen.PublicSpecView{Code: spec.Code, Label: spec.Label, DataType: spec.DataType, Unit: optional(spec.Unit),
			Values: spec.Values})
	}
	for _, option := range product.Options {
		values := make([]gen.PublicOptionValueView, 0, len(option.Values))
		for _, value := range option.Values {
			values = append(values, gen.PublicOptionValueView{Code: value.Code, Label: value.Label})
		}
		response.Options = append(response.Options, gen.PublicOptionView{Code: option.Code, Label: option.Label, Values: values})
	}
	for _, taxonID := range product.TaxonIDs {
		parsed, err := parseID(taxonID)
		if err != nil {
			return nil, err
		}
		response.TaxonIds = append(response.TaxonIds, parsed)
	}
	for _, attribute := range product.Attributes {
		response.Attributes = append(response.Attributes, gen.ProductAttributeDto{Code: attribute.Code, Values: attribute.Values})
	}
	for _, variant := range product.Variants {
		variantID, err := parseID(variant.ID)
		if err != nil {
			return nil, err
		}
		options := make([]gen.VariantOptionDto, 0, len(variant.Options))
		for _, option := range variant.Options {
			options = append(options, gen.VariantOptionDto{Code: option.Code, Value: option.Value})
		}
		response.Variants = append(response.Variants, gen.PublicVariantView{Id: variantID, Sku: variant.SKU, Options: options, Price: variant.Price, HasFile: variant.HasFile})
	}
	for _, media := range product.Media {
		mediaID, err := parseID(media.MediaID)
		if err != nil {
			return nil, err
		}
		variantID, err := optionalID(media.VariantID)
		if err != nil {
			return nil, err
		}
		response.Media = append(response.Media, gen.PublicMediaView{MediaId: mediaID, VariantId: variantID, Alt: optional(media.Alt)})
	}
	for _, alternate := range product.Alternates {
		response.Alternates = append(response.Alternates, gen.LocaleSlug{Locale: alternate.Locale, Slug: alternate.Slug})
	}
	return response, nil
}

// GetPublicProductSafety cài GET /products/{id}/safety.
func (server *Server) GetPublicProductSafety(ctx context.Context, request gen.GetPublicProductSafetyRequestObject) (gen.GetPublicProductSafetyResponseObject, error) {
	safety, err := server.handlers.StorefrontQueries.Safety(ctx, request.Id.String(), localeOrDefault(request.Params.Locale))
	if err != nil {
		return nil, err
	}
	response := gen.GetPublicProductSafety200JSONResponse{Warning: optional(safety.Warning), Usage: optional(safety.Usage),
		Claims: make([]gen.SafetyClaimView, 0, len(safety.Claims))}
	for _, claim := range safety.Claims {
		response.Claims = append(response.Claims, gen.SafetyClaimView{Kind: claim.Kind, Statement: claim.Statement})
	}
	return response, nil
}

// ListPublicSlugs cài GET /slugs/{kind}.
func (server *Server) ListPublicSlugs(ctx context.Context, request gen.ListPublicSlugsRequestObject) (gen.ListPublicSlugsResponseObject, error) {
	slugs, err := server.handlers.StorefrontQueries.PublicSlugs(ctx, string(request.Kind))
	if err != nil {
		return nil, err
	}
	response := make(gen.ListPublicSlugs200JSONResponse, 0, len(slugs))
	for _, slug := range slugs {
		id, err := parseID(slug.ID)
		if err != nil {
			return nil, err
		}
		response = append(response, gen.PublicSlug{Id: id, Locale: slug.Locale, Slug: slug.Slug})
	}
	return response, nil
}

// ResolveSlugRedirect cài GET /slug-redirects/{kind}/{slug}.
func (server *Server) ResolveSlugRedirect(ctx context.Context, request gen.ResolveSlugRedirectRequestObject) (gen.ResolveSlugRedirectResponseObject, error) {
	current, err := server.handlers.StorefrontQueries.ResolveSlugRedirect(ctx, string(request.Kind), request.Slug, localeOrDefault(request.Params.Locale))
	if err != nil {
		return nil, err
	}
	return gen.ResolveSlugRedirect200JSONResponse{Locale: current.Locale, Slug: current.Slug}, nil
}
