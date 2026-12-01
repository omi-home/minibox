package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"minibox/services/catalog/internal/app/query"
	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// detailVariantDocument là một biến thể trong cột jsonb variants của GetProductDetail.
type detailVariantDocument struct {
	ID           string                 `json:"id"`
	SKU          string                 `json:"sku"`
	TrackingMode string                 `json:"trackingMode"`
	SupplyMethod string                 `json:"supplyMethod"`
	Active       bool                   `json:"active"`
	WeightGrams  *int32                 `json:"weightGrams"`
	LengthMm     *int32                 `json:"lengthMm"`
	WidthMm      *int32                 `json:"widthMm"`
	HeightMm     *int32                 `json:"heightMm"`
	Images       []string               `json:"images"`
	Price        *int64                 `json:"price"`
	Options      []domain.VariantOption `json:"options"`
}

// found đổi pgx.ErrNoRows thành found = false.
func found(err error, action string) (bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: %s: %w", action, err)
	}
	return true, nil
}

// ProductDetail cài query.ProductReader.
func (reader *Reader) ProductDetail(ctx context.Context, id string) (query.ProductAdminDetail, bool, error) {
	row, err := reader.queries.GetProductDetail(ctx, id)
	if ok, err := found(err, "đọc sản phẩm"); !ok {
		return query.ProductAdminDetail{}, false, err
	}
	detail := query.ProductAdminDetail{ID: row.ID, ProductTypeID: row.ProductTypeID, CategoryID: row.CategoryID, Status: row.Status, Version: row.Version}
	var variants []detailVariantDocument
	if err := errors.Join(json.Unmarshal(row.Translations, &detail.Translations), json.Unmarshal(row.Attributes, &detail.Attributes),
		json.Unmarshal(row.TaxonIds, &detail.TaxonIDs), json.Unmarshal(row.Variants, &variants)); err != nil {
		return query.ProductAdminDetail{}, false, fmt.Errorf("store: giải jsonb sản phẩm: %w", err)
	}
	for _, variant := range variants {
		detail.Variants = append(detail.Variants, query.VariantRow{ID: variant.ID, SKU: variant.SKU, Options: variant.Options, Active: variant.Active,
			Price: variant.Price, Data: domain.VariantData{TrackingMode: variant.TrackingMode, SupplyMethod: variant.SupplyMethod,
				WeightGrams: variant.WeightGrams, LengthMm: variant.LengthMm, WidthMm: variant.WidthMm, HeightMm: variant.HeightMm, Images: variant.Images}})
	}
	return detail, true, nil
}

// StatusHistory cài query.ProductReader.
func (reader *Reader) StatusHistory(ctx context.Context, productID string) ([]query.StatusChangeRow, bool, error) {
	history, err := reader.queries.GetStatusHistory(ctx, productID)
	if ok, err := found(err, "đọc lịch sử trạng thái"); !ok {
		return nil, false, err
	}
	var documents []struct {
		FromStatus, ToStatus, Actor string
		Reason                      *string
		ChangedAt                   time.Time
	}
	if err := json.Unmarshal(history, &documents); err != nil {
		return nil, false, fmt.Errorf("store: giải lịch sử trạng thái: %w", err)
	}
	rows := make([]query.StatusChangeRow, 0, len(documents))
	for _, document := range documents {
		rows = append(rows, query.StatusChangeRow{FromStatus: document.FromStatus, ToStatus: document.ToStatus, Actor: document.Actor,
			Reason: valueOf(document.Reason), ChangedAt: document.ChangedAt})
	}
	return rows, true, nil
}

// PriceHistory cài query.ProductReader.
func (reader *Reader) PriceHistory(ctx context.Context, productID, variantID string) ([]query.PriceHistoryRow, bool, error) {
	history, err := reader.queries.GetPriceHistory(ctx, db.GetPriceHistoryParams{VariantID: variantID, ProductID: productID})
	if ok, err := found(err, "đọc lịch sử giá"); !ok {
		return nil, false, err
	}
	var rows []query.PriceHistoryRow
	if err := json.Unmarshal(history, &rows); err != nil {
		return nil, false, fmt.Errorf("store: giải lịch sử giá: %w", err)
	}
	return rows, true, nil
}

// VariantCost cài query.ProductReader.
func (reader *Reader) VariantCost(ctx context.Context, productID, variantID string) (*domain.CostEstimate, bool, error) {
	row, err := reader.queries.GetVariantCost(ctx, db.GetVariantCostParams{VariantID: variantID, ProductID: productID})
	if ok, err := found(err, "đọc chi phí biến thể"); !ok {
		return nil, false, err
	}
	if row.Material == nil {
		return nil, true, nil
	}
	return &domain.CostEstimate{Material: *row.Material, Machine: *row.Machine, Labor: *row.Labor, Parts: *row.Parts, PostProcessing: *row.PostProcessing,
		Waste: *row.Waste, Packaging: *row.Packaging}, true, nil
}

// VariantSKU cài query.ProductReader.
func (reader *Reader) VariantSKU(ctx context.Context, productID, variantID string) (string, bool, error) {
	sku, err := reader.queries.GetVariantSKU(ctx, db.GetVariantSKUParams{VariantID: variantID, ProductID: productID})
	ok, err := found(err, "đọc SKU")
	return sku, ok, err
}

// PublicPrices cài query.ProductReader.
func (reader *Reader) PublicPrices(ctx context.Context, ids []string) ([]query.VariantPrice, error) {
	rows, err := reader.queries.ListPublicPrices(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("store: đọc giá công khai: %w", err)
	}
	prices := make([]query.VariantPrice, 0, len(rows))
	for _, row := range rows {
		prices = append(prices, query.VariantPrice{VariantID: row.ID, Price: row.Price})
	}
	return prices, nil
}

// PublicSupply cài query.ProductReader.
func (reader *Reader) PublicSupply(ctx context.Context, variantID string) (string, int32, bool, error) {
	row, err := reader.queries.GetPublicSupply(ctx, variantID)
	ok, err := found(err, "đọc nguồn cung")
	return row.SupplyMethod, row.Available, ok, err
}

// ProductSafety cài query.ProductReader.
func (reader *Reader) ProductSafety(ctx context.Context, productID string) (query.ProductSafetyAdminView, bool, error) {
	row, err := reader.queries.GetProductSafety(ctx, productID)
	if ok, err := found(err, "đọc hồ sơ an toàn"); !ok {
		return query.ProductSafetyAdminView{}, false, err
	}
	view := query.ProductSafetyAdminView{RequiresSafetyInfo: row.RequiresSafetyInfo}
	if err := errors.Join(json.Unmarshal(row.Warnings, &view.Warnings), json.Unmarshal(row.Usage, &view.Usage), json.Unmarshal(row.Claims, &view.Claims)); err != nil {
		return query.ProductSafetyAdminView{}, false, fmt.Errorf("store: giải hồ sơ an toàn: %w", err)
	}
	return view, true, nil
}

// OpenRevision cài query.ProductReader: bản sửa chưa applied so với giá và hồ sơ an toàn đang bán (giá của biến thể không còn bị bỏ).
func (reader *Reader) OpenRevision(ctx context.Context, productID string) (query.ProductRevisionDiff, bool, error) {
	row, err := reader.queries.GetOpenRevision(ctx, productID)
	if ok, err := found(err, "đọc bản sửa"); !ok {
		return query.ProductRevisionDiff{}, false, err
	}
	revision, err := revisionFromRow(row)
	if err != nil {
		return query.ProductRevisionDiff{}, false, err
	}
	variants, err := reader.queries.ListVariantPrices(ctx, productID)
	if err != nil {
		return query.ProductRevisionDiff{}, false, fmt.Errorf("store: đọc giá đang bán: %w", err)
	}
	diff := query.ProductRevisionDiff{ID: revision.ID(), Status: revision.Status(), CreatedBy: revision.CreatedBy(), RejectReason: revision.RejectReason(),
		Version: revision.Version(), Prices: []query.PriceDiff{}}
	for _, proposal := range revision.Prices() {
		for _, variant := range variants {
			if variant.ID == proposal.VariantID {
				diff.Prices = append(diff.Prices, query.PriceDiff{VariantID: variant.ID, SKU: variant.Sku, Current: variant.Price, Proposed: proposal.Price})
			}
		}
	}
	if proposal := revision.Safety(); proposal != nil {
		live, _, err := reader.ProductSafety(ctx, productID)
		if err != nil {
			return query.ProductRevisionDiff{}, false, err
		}
		diff.Safety = &query.SafetyDiff{CurrentUsage: live.Usage, ProposedUsage: proposal.Usage, CurrentClaims: live.Claims, ProposedClaims: proposal.Claims}
	}
	return diff, true, nil
}
