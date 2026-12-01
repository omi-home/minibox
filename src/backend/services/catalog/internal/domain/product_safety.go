package domain

import (
	"slices"
)

// Giới hạn hồ sơ an toàn của sản phẩm (khớp CHECK ở product_usage, product_safety_claim_translation).
const (
	UsageMaxLength = 10000
	ClaimMaxLength = 1000
	MaxClaims      = 20
)

// Loại tuyên bố an toàn (giá trị cột product_safety_claim.kind, BRD §4.3).
const (
	ClaimAquaticSafety = "aquatic_safety"
	ClaimMaterial      = "material"
)

// ClaimKinds là mọi loại tuyên bố an toàn hợp lệ.
var ClaimKinds = []string{ClaimAquaticSafety, ClaimMaterial}

// SafetyClaim là một tuyên bố an toàn (thủy sinh, vật liệu) kèm upload tệp căn cứ và nội dung theo locale; thứ tự là vị trí
// trong danh sách. App kiểm upload là tệp căn cứ đã đạt kiểm trước khi gọi domain.
type SafetyClaim struct {
	Kind             string          `json:"kind"`
	EvidenceUploadID string          `json:"evidenceUploadId"`
	Statements       []LocalizedText `json:"statements"`
}

// ProductSafetyPayload là payload audit của ProductSafetyChanged.
type ProductSafetyPayload struct {
	ProductID string          `json:"productId"`
	Usage     []LocalizedText `json:"usage"`
	Claims    []SafetyClaim   `json:"claims"`
}

// cleanSafety chuẩn hoá hồ sơ an toàn: thông tin sử dụng (locale không lặp, có DefaultLocale nếu không rỗng, mỗi bản
// 1..UsageMaxLength) và tối đa MaxClaims tuyên bố (loại hợp lệ, có tệp căn cứ, nội dung không rỗng có DefaultLocale, mỗi bản
// 1..ClaimMaxLength). Lỗi: ErrUsageInvalid, ErrClaimInvalid, ErrClaimEvidenceMissing.
func cleanSafety(usage []LocalizedText, claims []SafetyClaim) ([]LocalizedText, []SafetyClaim, error) {
	cleanUsage, ok := cleanLocalizedTexts(usage, UsageMaxLength)
	if !ok {
		return nil, nil, ErrUsageInvalid
	}
	if len(claims) > MaxClaims {
		return nil, nil, ErrClaimInvalid
	}
	cleanClaims := make([]SafetyClaim, 0, len(claims))
	for _, claim := range claims {
		if !slices.Contains(ClaimKinds, claim.Kind) {
			return nil, nil, ErrClaimInvalid
		}
		if claim.EvidenceUploadID == "" {
			return nil, nil, ErrClaimEvidenceMissing
		}
		statements, ok := cleanLocalizedTexts(claim.Statements, ClaimMaxLength)
		if !ok || len(statements) == 0 {
			return nil, nil, ErrClaimInvalid
		}
		cleanClaims = append(cleanClaims, SafetyClaim{Kind: claim.Kind, EvidenceUploadID: claim.EvidenceUploadID, Statements: statements})
	}
	return cleanUsage, cleanClaims, nil
}

// SetSafety thay thông tin sử dụng và tuyên bố an toàn (kiểm như cleanSafety), ghi nhận ProductSafetyChanged.
// Lỗi (không đổi gì): ErrUsageInvalid, ErrClaimInvalid, ErrClaimEvidenceMissing.
func (product *Product) SetSafety(usage []LocalizedText, claims []SafetyClaim) error {
	cleanUsage, cleanClaims, err := cleanSafety(usage, claims)
	if err != nil {
		return err
	}
	product.usage, product.claims = cleanUsage, cleanClaims
	product.record("ProductSafetyChanged", ProductAggregateType, product.id, ProductSafetyPayload{ProductID: product.id, Usage: cleanUsage, Claims: cleanClaims})
	return nil
}

// MissingSafetyInfo báo nhóm productType bắt buộc thông tin an toàn mà sản phẩm chưa có thông tin sử dụng.
func (product *Product) MissingSafetyInfo(productType *ProductType) bool {
	return productType.RequiresSafetyInfo() && len(product.usage) == 0
}

// Usage trả thông tin sử dụng theo locale (bản sao).
func (product *Product) Usage() []LocalizedText { return slices.Clone(product.usage) }

// Claims trả tuyên bố an toàn theo thứ tự (bản sao).
func (product *Product) Claims() []SafetyClaim { return slices.Clone(product.claims) }
