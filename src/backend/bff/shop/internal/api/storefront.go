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
