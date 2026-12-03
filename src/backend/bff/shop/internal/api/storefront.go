package api

import (
	"context"
	"fmt"

	"minibox/bff/shop/internal/api/gen"
	"minibox/bff/shop/internal/clients/catalog"
)

// GetStorefront cài GET /api/storefront: cây danh mục và bộ sưu tập công khai của catalog theo locale của trang (cùng cách chọn
// locale với /api/ui). Catalog lỗi hoặc không gọi được → ErrServiceUnavailable (500 như lỗi hạ tầng khác); shop tự hiện trạng thái lỗi.
func (server *Server) GetStorefront(ctx context.Context, request gen.GetStorefrontRequestObject) (gen.GetStorefrontResponseObject, error) {
	locale := pageLocale(request.Params.Locale, server.messages.Locales(ctx))
	categories, err := server.catalog.GetCategoryTreeWithResponse(ctx, &catalog.GetCategoryTreeParams{Locale: &locale})
	if err != nil {
		return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
	}
	if categories.JSON200 == nil {
		return nil, fmt.Errorf("%w: catalog /categories mã %d", ErrServiceUnavailable, categories.StatusCode())
	}
	collections, err := server.catalog.GetCollectionsWithResponse(ctx, &catalog.GetCollectionsParams{Locale: &locale})
	if err != nil {
		return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
	}
	if collections.JSON200 == nil {
		return nil, fmt.Errorf("%w: catalog /collections mã %d", ErrServiceUnavailable, collections.StatusCode())
	}
	response := gen.GetStorefront200JSONResponse{Categories: storefrontCategories(*categories.JSON200), Collections: []gen.StorefrontTaxon{}}
	for _, collection := range *collections.JSON200 {
		response.Collections = append(response.Collections, gen.StorefrontTaxon{Id: collection.Id.String(), Locale: collection.Locale,
			Name: collection.Name, Description: collection.Description, Slug: collection.Slug})
	}
	return response, nil
}

// storefrontCategories đổi cây danh mục của catalog sang kiểu của bff-shop (đệ quy theo children, giữ thứ tự).
func storefrontCategories(nodes []catalog.CategoryTreeNode) []gen.StorefrontCategory {
	categories := make([]gen.StorefrontCategory, 0, len(nodes))
	for _, node := range nodes {
		categories = append(categories, gen.StorefrontCategory{Id: node.Id.String(), Locale: node.Locale, Name: node.Name,
			Description: node.Description, Slug: node.Slug, Children: storefrontCategories(node.Children)})
	}
	return categories
}

// searchLimit là số biến thể tối đa lấy từ catalog cho một trang danh sách (giới hạn của catalog).
// ponytail: chưa phân trang (catalog chưa có offset); thêm offset/cursor khi danh mục vượt 50 biến thể.
const searchLimit int32 = 50

// SearchProducts cài GET /api/search: gọi catalog /search và /search/facets cùng tham số (locale theo trang như /api/ui), gom
// biến thể theo sản phẩm giữ thứ tự của catalog, giá là giá thấp nhất của các biến thể khớp. Catalog từ chối tham số → 400 giữ mã
// của catalog; catalog lỗi → ErrServiceUnavailable.
func (server *Server) SearchProducts(ctx context.Context, request gen.SearchProductsRequestObject) (gen.SearchProductsResponseObject, error) {
	params := request.Params
	locale := pageLocale(params.Locale, server.messages.Locales(ctx))
	limit := searchLimit
	var sort *catalog.SearchCatalogParamsSort
	if params.Sort != nil {
		value := catalog.SearchCatalogParamsSort(*params.Sort)
		sort = &value
	}
	hits, err := server.catalog.SearchCatalogWithResponse(ctx, &catalog.SearchCatalogParams{Q: params.Q, Locale: &locale, Limit: &limit,
		CategoryId: params.CategoryId, TaxonId: params.TaxonId, MinPrice: params.MinPrice, MaxPrice: params.MaxPrice, InStock: params.InStock,
		NeedsPrint: params.NeedsPrint, HasFile: params.HasFile, Sort: sort})
	if err != nil {
		return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
	}
	if hits.JSON200 == nil {
		return nil, catalogError(hits.StatusCode(), hits.ApplicationproblemJSONDefault)
	}
	facets, err := server.catalog.SearchCatalogFacetsWithResponse(ctx, &catalog.SearchCatalogFacetsParams{Q: params.Q, Locale: &locale, Limit: &limit,
		CategoryId: params.CategoryId, TaxonId: params.TaxonId, MinPrice: params.MinPrice, MaxPrice: params.MaxPrice, InStock: params.InStock,
		NeedsPrint: params.NeedsPrint, HasFile: params.HasFile, Sort: (*catalog.SearchCatalogFacetsParamsSort)(sort)})
	if err != nil {
		return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
	}
	if facets.JSON200 == nil {
		return nil, catalogError(facets.StatusCode(), facets.ApplicationproblemJSONDefault)
	}
	response := gen.SearchProducts200JSONResponse{Products: productCards(*hits.JSON200), Facets: gen.SearchFacets{InStock: facets.JSON200.Flags.InStock,
		NeedsPrint: facets.JSON200.Flags.NeedsPrint, HasFile: facets.JSON200.Flags.HasFile}}
	response.Facets.Categories = make([]gen.CategoryFacet, 0, len(facets.JSON200.Categories))
	for _, facet := range facets.JSON200.Categories {
		response.Facets.Categories = append(response.Facets.Categories, gen.CategoryFacet{CategoryId: facet.CategoryId.String(), Count: facet.Count})
	}
	return response, nil
}

// productCards gom biến thể theo sản phẩm: vị trí của sản phẩm là vị trí biến thể đầu tiên, giá là giá thấp nhất có giá.
func productCards(hits []catalog.SearchHit) []gen.ProductCard {
	cards := []gen.ProductCard{}
	positions := map[string]int{}
	for _, hit := range hits {
		id := hit.ProductId.String()
		position, seen := positions[id]
		if !seen {
			positions[id] = len(cards)
			cards = append(cards, gen.ProductCard{Id: id, Slug: hit.Slug, Name: hit.Name, Price: hit.Price, VariantCount: 1})
			continue
		}
		card := &cards[position]
		card.VariantCount++
		if hit.Price != nil && (card.Price == nil || *hit.Price < *card.Price) {
			card.Price = hit.Price
		}
	}
	return cards
}

// ResolveSlugRedirect cài GET /api/slug-redirects/{kind}/{slug}: slug hiện hành của đối tượng công khai từng dùng slug cũ, theo
// locale của trang; catalog 404 → 404.
func (server *Server) ResolveSlugRedirect(ctx context.Context, request gen.ResolveSlugRedirectRequestObject) (gen.ResolveSlugRedirectResponseObject, error) {
	locale := pageLocale(request.Params.Locale, server.messages.Locales(ctx))
	current, err := server.catalog.ResolveSlugRedirectWithResponse(ctx, catalog.ResolveSlugRedirectParamsKind(request.Kind), request.Slug,
		&catalog.ResolveSlugRedirectParams{Locale: &locale})
	if err != nil {
		return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
	}
	if current.JSON200 == nil {
		return nil, catalogError(current.StatusCode(), current.ApplicationproblemJSONDefault)
	}
	return gen.ResolveSlugRedirect200JSONResponse{Locale: current.JSON200.Locale, Slug: current.JSON200.Slug}, nil
}

// ListPublicSlugs cài GET /api/slugs/{kind}: slug hiện hành mọi locale của đối tượng công khai loại kind từ catalog.
func (server *Server) ListPublicSlugs(ctx context.Context, request gen.ListPublicSlugsRequestObject) (gen.ListPublicSlugsResponseObject, error) {
	slugs, err := server.catalog.ListPublicSlugsWithResponse(ctx, catalog.ListPublicSlugsParamsKind(request.Kind))
	if err != nil {
		return nil, fmt.Errorf("%w: gọi catalog: %w", ErrServiceUnavailable, err)
	}
	if slugs.JSON200 == nil {
		return nil, catalogError(slugs.StatusCode(), slugs.ApplicationproblemJSONDefault)
	}
	response := make(gen.ListPublicSlugs200JSONResponse, 0, len(*slugs.JSON200))
	for _, slug := range *slugs.JSON200 {
		response = append(response, gen.PublicSlug{Id: slug.Id, Locale: slug.Locale, Slug: slug.Slug})
	}
	return response, nil
}

// catalogError đổi lỗi catalog (mã + ProblemDetails, có thể nil) thành lỗi của BFF cùng mã (xem upstreamError).
func catalogError(status int, problem *catalog.Problem) error {
	if problem == nil {
		return upstreamError(status, "", "")
	}
	code, detail := "", ""
	if problem.Code != nil {
		code = *problem.Code
	}
	if problem.Detail != nil {
		detail = *problem.Detail
	}
	return upstreamError(status, code, detail)
}
