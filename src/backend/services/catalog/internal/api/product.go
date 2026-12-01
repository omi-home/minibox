package api

import (
	"context"
	"strings"

	"minibox/services/catalog/internal/api/gen"
	"minibox/services/catalog/internal/app/command"
	"minibox/services/catalog/internal/domain"
)

// ---- Chuyển đổi gen ↔ app/domain cho sản phẩm ----

func toProductTexts(items []gen.ProductTranslationDto) []domain.ProductText {
	texts := make([]domain.ProductText, 0, len(items))
	for _, item := range items {
		texts = append(texts, domain.ProductText{Locale: item.Locale, Name: item.Name, Description: valueOf(item.Description), Slug: item.Slug,
			SeoTitle: valueOf(item.SeoTitle), SeoDescription: valueOf(item.SeoDescription)})
	}
	return texts
}

func fromProductTexts(texts []domain.ProductText) []gen.ProductTranslationDto {
	items := make([]gen.ProductTranslationDto, 0, len(texts))
	for _, text := range texts {
		items = append(items, gen.ProductTranslationDto{Locale: text.Locale, Name: text.Name, Description: optional(text.Description), Slug: text.Slug,
			SeoTitle: optional(text.SeoTitle), SeoDescription: optional(text.SeoDescription)})
	}
	return items
}

func toAttributeValues(items []gen.ProductAttributeDto) []domain.AttributeValueInput {
	values := make([]domain.AttributeValueInput, 0, len(items))
	for _, item := range items {
		values = append(values, domain.AttributeValueInput{Code: item.Code, Values: item.Values})
	}
	return values
}

func toVariantData(item gen.VariantDataDto) domain.VariantData {
	return domain.VariantData{TrackingMode: item.TrackingMode, SupplyMethod: item.SupplyMethod, WeightGrams: item.WeightGrams, LengthMm: item.LengthMm,
		WidthMm: item.WidthMm, HeightMm: item.HeightMm, Images: item.Images}
}

func fromVariantData(data domain.VariantData) gen.VariantDataDto {
	images := data.Images
	if images == nil {
		images = []string{}
	}
	return gen.VariantDataDto{TrackingMode: data.TrackingMode, SupplyMethod: data.SupplyMethod, WeightGrams: data.WeightGrams, LengthMm: data.LengthMm,
		WidthMm: data.WidthMm, HeightMm: data.HeightMm, Images: images}
}

func fromLocalizedTexts(texts []domain.LocalizedText) []gen.LocalizedTextDto {
	items := make([]gen.LocalizedTextDto, 0, len(texts))
	for _, text := range texts {
		items = append(items, gen.LocalizedTextDto{Locale: text.Locale, Text: text.Text})
	}
	return items
}

func toClaims(items []gen.SafetyClaimDto) []domain.SafetyClaim {
	claims := make([]domain.SafetyClaim, 0, len(items))
	for _, item := range items {
		claims = append(claims, domain.SafetyClaim{Kind: item.Kind, EvidenceUploadID: evidenceID(item.EvidenceUploadId.String()),
			Statements: toLocalizedTexts(item.Statements)})
	}
	return claims
}

// evidenceID coi UUID rỗng (00000000-…) là "không gắn tệp căn cứ".
func evidenceID(id string) string {
	if strings.Trim(id, "0-") == "" {
		return ""
	}
	return id
}

func fromClaims(claims []domain.SafetyClaim) ([]gen.SafetyClaimDto, error) {
	items := make([]gen.SafetyClaimDto, 0, len(claims))
	for _, claim := range claims {
		evidence, err := parseID(claim.EvidenceUploadID)
		if err != nil {
			return nil, err
		}
		items = append(items, gen.SafetyClaimDto{Kind: claim.Kind, EvidenceUploadId: evidence, Statements: fromLocalizedTexts(claim.Statements)})
	}
	return items, nil
}

// ---- Sản phẩm ----

// CreateProduct cài POST /admin/products.
func (server *Server) CreateProduct(ctx context.Context, request gen.CreateProductRequestObject) (gen.CreateProductResponseObject, error) {
	id, err := server.handlers.ProductCommands.Create(ctx, command.CreateProductInput{ProductTypeID: request.Body.ProductTypeId.String(),
		CategoryID: request.Body.CategoryId.String(), Translations: toProductTexts(request.Body.Translations), Attributes: toAttributeValues(request.Body.Attributes)})
	if err != nil {
		return nil, err
	}
	return gen.CreateProduct200JSONResponse{CreatedIdJSONResponse: gen.CreatedIdJSONResponse(id)}, nil
}

// GetProduct cài GET /admin/products/{id}.
func (server *Server) GetProduct(ctx context.Context, request gen.GetProductRequestObject) (gen.GetProductResponseObject, error) {
	detail, err := server.handlers.ProductQueries.Detail(ctx, request.Id.String())
	if err != nil {
		return nil, err
	}
	response := gen.GetProduct200JSONResponse{Status: detail.Status, Version: detail.Version, Translations: fromProductTexts(detail.Translations),
		Attributes: make([]gen.ProductAttributeDto, 0, len(detail.Attributes)), TaxonIds: make([]gen.Id, 0, len(detail.TaxonIDs)),
		Variants: make([]gen.ProductVariantDto, 0, len(detail.Variants))}
	if response.Id, err = parseID(detail.ID); err != nil {
		return nil, err
	}
	if response.ProductTypeId, err = parseID(detail.ProductTypeID); err != nil {
		return nil, err
	}
	if response.CategoryId, err = parseID(detail.CategoryID); err != nil {
		return nil, err
	}
	for _, attribute := range detail.Attributes {
		response.Attributes = append(response.Attributes, gen.ProductAttributeDto{Code: attribute.Code, Values: attribute.Values})
	}
	for _, taxonID := range detail.TaxonIDs {
		id, err := parseID(taxonID)
		if err != nil {
			return nil, err
		}
		response.TaxonIds = append(response.TaxonIds, id)
	}
	for _, variant := range detail.Variants {
		id, err := parseID(variant.ID)
		if err != nil {
			return nil, err
		}
		options := make([]gen.VariantOptionDto, 0, len(variant.Options))
		for _, option := range variant.Options {
			options = append(options, gen.VariantOptionDto{Code: option.Code, Value: option.Value})
		}
		response.Variants = append(response.Variants, gen.ProductVariantDto{Id: id, Sku: variant.SKU, Options: options, Active: variant.Active,
			Data: fromVariantData(variant.Data), Price: variant.Price})
	}
	return response, nil
}

// UpdateProduct cài PUT /admin/products/{id}.
func (server *Server) UpdateProduct(ctx context.Context, request gen.UpdateProductRequestObject) (gen.UpdateProductResponseObject, error) {
	err := server.handlers.ProductCommands.Update(ctx, command.UpdateProductInput{ID: request.Id.String(), ProductTypeID: request.Body.ProductTypeId.String(),
		CategoryID: request.Body.CategoryId.String(), Translations: toProductTexts(request.Body.Translations), Attributes: toAttributeValues(request.Body.Attributes),
		Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.UpdateProduct204Response{}, nil
}

func (server *Server) setProductTaxa(ctx context.Context, kind string, productID gen.Id, body *gen.SetProductTaxaRequest) error {
	ids := make([]string, 0, len(body.Ids))
	for _, id := range body.Ids {
		ids = append(ids, id.String())
	}
	return server.handlers.ProductCommands.SetTaxa(ctx, command.SetProductTaxaInput{Kind: kind, ProductID: productID.String(), TaxonIDs: ids})
}

// SetProductCollections cài PUT /admin/products/{id}/collections.
func (server *Server) SetProductCollections(ctx context.Context, request gen.SetProductCollectionsRequestObject) (gen.SetProductCollectionsResponseObject, error) {
	if err := server.setProductTaxa(ctx, domain.TaxonKindCollection, request.Id, request.Body); err != nil {
		return nil, err
	}
	return gen.SetProductCollections204Response{}, nil
}

// SetProductTags cài PUT /admin/products/{id}/tags.
func (server *Server) SetProductTags(ctx context.Context, request gen.SetProductTagsRequestObject) (gen.SetProductTagsResponseObject, error) {
	if err := server.setProductTaxa(ctx, domain.TaxonKindTag, request.Id, request.Body); err != nil {
		return nil, err
	}
	return gen.SetProductTags204Response{}, nil
}

// ---- Biến thể ----

// AddVariant cài POST /admin/products/{id}/variants.
func (server *Server) AddVariant(ctx context.Context, request gen.AddVariantRequestObject) (gen.AddVariantResponseObject, error) {
	options := make([]domain.VariantOption, 0, len(request.Body.Options))
	for _, option := range request.Body.Options {
		options = append(options, domain.VariantOption{Code: option.Code, Value: option.Value})
	}
	id, err := server.handlers.ProductCommands.AddVariant(ctx, command.AddVariantInput{ProductID: request.Id.String(), SKU: request.Body.Sku, Options: options,
		Data: toVariantData(request.Body.Data), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.AddVariant200JSONResponse{CreatedIdJSONResponse: gen.CreatedIdJSONResponse(id)}, nil
}

// UpdateVariant cài PUT /admin/products/{id}/variants/{variantId}.
func (server *Server) UpdateVariant(ctx context.Context, request gen.UpdateVariantRequestObject) (gen.UpdateVariantResponseObject, error) {
	err := server.handlers.ProductCommands.UpdateVariant(ctx, command.UpdateVariantInput{ProductID: request.Id.String(), VariantID: request.VariantId.String(),
		Data: toVariantData(request.Body.Data), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.UpdateVariant204Response{}, nil
}

// SetVariantActive cài PUT /admin/products/{id}/variants/{variantId}/active.
func (server *Server) SetVariantActive(ctx context.Context, request gen.SetVariantActiveRequestObject) (gen.SetVariantActiveResponseObject, error) {
	err := server.handlers.ProductCommands.SetVariantActive(ctx, command.SetVariantActiveInput{ProductID: request.Id.String(), VariantID: request.VariantId.String(),
		Active: request.Body.Active, Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.SetVariantActive204Response{}, nil
}

// GetVariantBarcode cài GET /admin/products/{id}/variants/{variantId}/barcode.
func (server *Server) GetVariantBarcode(ctx context.Context, request gen.GetVariantBarcodeRequestObject) (gen.GetVariantBarcodeResponseObject, error) {
	svg, err := server.handlers.ProductQueries.Barcode(ctx, request.Id.String(), request.VariantId.String(), string(request.Params.Kind))
	if err != nil {
		return nil, err
	}
	return gen.GetVariantBarcode200ImagesvgXmlResponse{Body: strings.NewReader(svg), ContentLength: int64(len(svg))}, nil
}

// SetVariantPrice cài PUT /admin/products/{id}/variants/{variantId}/price.
func (server *Server) SetVariantPrice(ctx context.Context, request gen.SetVariantPriceRequestObject) (gen.SetVariantPriceResponseObject, error) {
	err := server.handlers.ProductCommands.SetVariantPrice(ctx, command.SetVariantPriceInput{ProductID: request.Id.String(), VariantID: request.VariantId.String(),
		Price: request.Body.Price, Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.SetVariantPrice204Response{}, nil
}

// GetVariantPriceHistory cài GET /admin/products/{id}/variants/{variantId}/prices.
func (server *Server) GetVariantPriceHistory(ctx context.Context, request gen.GetVariantPriceHistoryRequestObject) (gen.GetVariantPriceHistoryResponseObject, error) {
	rows, err := server.handlers.ProductQueries.PriceHistory(ctx, request.Id.String(), request.VariantId.String())
	if err != nil {
		return nil, err
	}
	response := make(gen.GetVariantPriceHistory200JSONResponse, 0, len(rows))
	for _, row := range rows {
		response = append(response, gen.VariantPriceHistoryRow{Price: row.Price, ChangedBy: row.ChangedBy, ChangedAt: row.ChangedAt})
	}
	return response, nil
}

// GetVariantCost cài GET /admin/products/{id}/variants/{variantId}/cost.
func (server *Server) GetVariantCost(ctx context.Context, request gen.GetVariantCostRequestObject) (gen.GetVariantCostResponseObject, error) {
	cost, err := server.handlers.ProductQueries.VariantCost(ctx, request.Id.String(), request.VariantId.String())
	if err != nil {
		return nil, err
	}
	return gen.GetVariantCost200JSONResponse{Material: cost.Material, Machine: cost.Machine, Labor: cost.Labor, Parts: cost.Parts,
		PostProcessing: cost.PostProcessing, Waste: cost.Waste, Packaging: cost.Packaging, Total: cost.Total()}, nil
}

// SetVariantCost cài PUT /admin/products/{id}/variants/{variantId}/cost.
func (server *Server) SetVariantCost(ctx context.Context, request gen.SetVariantCostRequestObject) (gen.SetVariantCostResponseObject, error) {
	body := request.Body
	err := server.handlers.ProductCommands.SetVariantCost(ctx, command.SetVariantCostInput{ProductID: request.Id.String(), VariantID: request.VariantId.String(),
		Cost: domain.CostEstimate{Material: body.Material, Machine: body.Machine, Labor: body.Labor, Parts: body.Parts, PostProcessing: body.PostProcessing,
			Waste: body.Waste, Packaging: body.Packaging}, Version: body.Version})
	if err != nil {
		return nil, err
	}
	return gen.SetVariantCost204Response{}, nil
}

// GetVariantPrices cài GET /variants/prices.
func (server *Server) GetVariantPrices(ctx context.Context, request gen.GetVariantPricesRequestObject) (gen.GetVariantPricesResponseObject, error) {
	ids := make([]string, 0, len(request.Params.Ids))
	for _, id := range request.Params.Ids {
		ids = append(ids, id.String())
	}
	prices, err := server.handlers.ProductQueries.Prices(ctx, ids)
	if err != nil {
		return nil, err
	}
	response := make(gen.GetVariantPrices200JSONResponse, 0, len(prices))
	for _, price := range prices {
		id, err := parseID(price.VariantID)
		if err != nil {
			return nil, err
		}
		response = append(response, gen.VariantPriceView{VariantId: id, Price: price.Price})
	}
	return response, nil
}

// GetVariantSupply cài GET /variants/{variantId}/supply.
func (server *Server) GetVariantSupply(ctx context.Context, request gen.GetVariantSupplyRequestObject) (gen.GetVariantSupplyResponseObject, error) {
	quantity := int32(1)
	if request.Params.Quantity != nil {
		quantity = *request.Params.Quantity
	}
	supply, err := server.handlers.ProductQueries.Supply(ctx, request.VariantId.String(), quantity)
	if err != nil {
		return nil, err
	}
	return gen.GetVariantSupply200JSONResponse{SupplyMethod: supply.SupplyMethod, Available: supply.Available, FromStock: supply.FromStock,
		ToMake: supply.ToMake, Unavailable: supply.Unavailable, Labels: supply.Labels}, nil
}

// ---- Xuất bản và bản sửa ----

// GetProductStatusHistory cài GET /admin/products/{id}/status-history.
func (server *Server) GetProductStatusHistory(ctx context.Context, request gen.GetProductStatusHistoryRequestObject) (gen.GetProductStatusHistoryResponseObject, error) {
	rows, err := server.handlers.ProductQueries.StatusHistory(ctx, request.Id.String())
	if err != nil {
		return nil, err
	}
	response := make(gen.GetProductStatusHistory200JSONResponse, 0, len(rows))
	for _, row := range rows {
		response = append(response, gen.ProductStatusChangeRow{FromStatus: row.FromStatus, ToStatus: row.ToStatus, Actor: row.Actor,
			Reason: optional(row.Reason), ChangedAt: row.ChangedAt})
	}
	return response, nil
}

// SubmitProduct cài POST /admin/products/{id}/submit.
func (server *Server) SubmitProduct(ctx context.Context, request gen.SubmitProductRequestObject) (gen.SubmitProductResponseObject, error) {
	if err := server.handlers.ProductCommands.Submit(ctx, command.SubmitProductInput{ProductID: request.Id.String(), Version: request.Body.Version}); err != nil {
		return nil, err
	}
	return gen.SubmitProduct204Response{}, nil
}

// ReviewProduct cài POST /admin/products/{id}/review.
func (server *Server) ReviewProduct(ctx context.Context, request gen.ReviewProductRequestObject) (gen.ReviewProductResponseObject, error) {
	err := server.handlers.ProductCommands.Review(ctx, command.ReviewProductInput{ProductID: request.Id.String(), Action: request.Body.Action,
		Reason: valueOf(request.Body.Reason), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.ReviewProduct204Response{}, nil
}

// ReviewProducts cài POST /admin/products/review-batch.
func (server *Server) ReviewProducts(ctx context.Context, request gen.ReviewProductsRequestObject) (gen.ReviewProductsResponseObject, error) {
	items := make([]command.ReviewItem, 0, len(request.Body.Items))
	for _, item := range request.Body.Items {
		items = append(items, command.ReviewItem{ProductID: item.ProductId.String(), Version: item.Version})
	}
	results, err := server.handlers.ProductCommands.ReviewBatch(ctx, command.ReviewProductsInput{Action: request.Body.Action, Reason: valueOf(request.Body.Reason),
		Items: items})
	if err != nil {
		return nil, err
	}
	response := make(gen.ReviewProducts200JSONResponse, 0, len(results))
	for _, result := range results {
		id, err := parseID(result.ProductID)
		if err != nil {
			return nil, err
		}
		item := gen.ReviewItemResult{ProductId: id, Succeeded: result.Succeeded, Code: optional(result.Code), Message: optional(result.Message)}
		if result.Details != nil {
			item.Details = &result.Details
		}
		response = append(response, item)
	}
	return response, nil
}

// GetProductRevision cài GET /admin/products/{id}/revision.
func (server *Server) GetProductRevision(ctx context.Context, request gen.GetProductRevisionRequestObject) (gen.GetProductRevisionResponseObject, error) {
	diff, err := server.handlers.ProductQueries.Revision(ctx, request.Id.String())
	if err != nil {
		return nil, err
	}
	response := gen.GetProductRevision200JSONResponse{Status: diff.Status, CreatedBy: diff.CreatedBy, RejectReason: optional(diff.RejectReason),
		Version: diff.Version, Prices: make([]gen.PriceDiff, 0, len(diff.Prices))}
	if response.Id, err = parseID(diff.ID); err != nil {
		return nil, err
	}
	for _, price := range diff.Prices {
		id, err := parseID(price.VariantID)
		if err != nil {
			return nil, err
		}
		response.Prices = append(response.Prices, gen.PriceDiff{VariantId: id, Sku: price.SKU, Current: price.Current, Proposed: price.Proposed})
	}
	if safety := diff.Safety; safety != nil {
		currentClaims, err := fromClaims(safety.CurrentClaims)
		if err != nil {
			return nil, err
		}
		proposedClaims, err := fromClaims(safety.ProposedClaims)
		if err != nil {
			return nil, err
		}
		response.Safety = &gen.SafetyDiff{CurrentUsage: fromLocalizedTexts(safety.CurrentUsage), ProposedUsage: fromLocalizedTexts(safety.ProposedUsage),
			CurrentClaims: currentClaims, ProposedClaims: proposedClaims}
	}
	return response, nil
}

// SubmitProductRevision cài POST /admin/products/{id}/revision/submit.
func (server *Server) SubmitProductRevision(ctx context.Context, request gen.SubmitProductRevisionRequestObject) (gen.SubmitProductRevisionResponseObject, error) {
	if err := server.handlers.ProductCommands.SubmitRevision(ctx, command.SubmitProductInput{ProductID: request.Id.String(), Version: request.Body.Version}); err != nil {
		return nil, err
	}
	return gen.SubmitProductRevision204Response{}, nil
}

// ReviewProductRevision cài POST /admin/products/{id}/revision/review.
func (server *Server) ReviewProductRevision(ctx context.Context, request gen.ReviewProductRevisionRequestObject) (gen.ReviewProductRevisionResponseObject, error) {
	err := server.handlers.ProductCommands.ReviewRevision(ctx, command.ReviewRevisionInput{ProductID: request.Id.String(), Action: request.Body.Action,
		Reason: valueOf(request.Body.Reason), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.ReviewProductRevision204Response{}, nil
}

// ---- Hồ sơ an toàn ----

// GetProductSafety cài GET /admin/products/{id}/safety.
func (server *Server) GetProductSafety(ctx context.Context, request gen.GetProductSafetyRequestObject) (gen.GetProductSafetyResponseObject, error) {
	view, err := server.handlers.ProductQueries.Safety(ctx, request.Id.String())
	if err != nil {
		return nil, err
	}
	claims, err := fromClaims(view.Claims)
	if err != nil {
		return nil, err
	}
	return gen.GetProductSafety200JSONResponse{RequiresSafetyInfo: view.RequiresSafetyInfo, Warnings: fromLocalizedTexts(view.Warnings),
		Usage: fromLocalizedTexts(view.Usage), Claims: claims}, nil
}

// SetProductSafety cài PUT /admin/products/{id}/safety.
func (server *Server) SetProductSafety(ctx context.Context, request gen.SetProductSafetyRequestObject) (gen.SetProductSafetyResponseObject, error) {
	err := server.handlers.ProductCommands.SetSafety(ctx, command.SetProductSafetyInput{ProductID: request.Id.String(), Usage: toLocalizedTexts(request.Body.Usage),
		Claims: toClaims(request.Body.Claims), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.SetProductSafety204Response{}, nil
}
