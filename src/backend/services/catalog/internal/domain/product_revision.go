package domain

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Trạng thái của ProductRevision (giá trị cột product_revision.status).
const (
	RevisionStatusDraft    = "draft"
	RevisionStatusInReview = "in_review"
	RevisionStatusRejected = "rejected"
	RevisionStatusApplied  = "applied"
)

// ProductRevisionAggregateType là AggregateType của event của ProductRevision.
const ProductRevisionAggregateType = "ProductRevision"

// PriceProposal là giá bán đề xuất cho một biến thể trong bản sửa.
type PriceProposal struct {
	VariantID string
	Price     int64
}

// SafetyProposal là hồ sơ an toàn đề xuất (thay trọn) trong bản sửa.
type SafetyProposal struct {
	Usage  []LocalizedText
	Claims []SafetyClaim
}

// ProductRevisionPayload là payload audit của ProductRevisionChanged.
type ProductRevisionPayload struct {
	ProductID  string `json:"productId"`
	RevisionID string `json:"revisionId"`
	Status     string `json:"status"`
	Actor      string `json:"actor"`
	Reason     string `json:"reason,omitempty"`
}

// ProductRevision là bản sửa giá/hồ sơ an toàn của sản phẩm đang bán (BR-CAT-05, ac239_4): bản đang bán giữ nguyên tới khi
// bản sửa được duyệt rồi áp vào. Mỗi sản phẩm tối đa một bản sửa chưa applied (unique index); draft/rejected sửa tiếp được,
// in_review khoá; người gửi không tự duyệt.
type ProductRevision struct {
	id           string
	productID    string
	status       string
	createdBy    string
	submittedBy  string
	rejectReason string
	prices       []PriceProposal
	safety       *SafetyProposal
	version      int64
	events
}

// NewProductRevision mở bản sửa nháp id (UUIDv7 do app sinh) cho sản phẩm productID do actor tạo, ghi nhận ProductRevisionChanged.
func NewProductRevision(id, productID, actor string) *ProductRevision {
	revision := &ProductRevision{id: id, productID: productID, status: RevisionStatusDraft, createdBy: actor}
	revision.recordChange(actor, "")
	return revision
}

// RestoreProductRevision dựng lại bản sửa đã lưu; chỉ repository ở tầng store dùng, không kiểm lại bất biến.
func RestoreProductRevision(id, productID, status, createdBy, submittedBy, rejectReason string, prices []PriceProposal, safety *SafetyProposal,
	version int64) *ProductRevision {
	return &ProductRevision{id: id, productID: productID, status: status, createdBy: createdBy, submittedBy: submittedBy, rejectReason: rejectReason,
		prices: prices, safety: safety, version: version}
}

func (revision *ProductRevision) locked() bool {
	return revision.status == RevisionStatusInReview || revision.status == RevisionStatusApplied
}

// StagePrice đặt giá đề xuất (1..MaxPrice) cho biến thể variantID của product (thay đề xuất cũ cùng biến thể); bản bị từ
// chối quay về nháp. Lỗi: ErrRevisionLocked, ErrPriceInvalid, ErrVariantNotFound.
func (revision *ProductRevision) StagePrice(product *Product, variantID string, price int64) error {
	if revision.locked() {
		return ErrRevisionLocked
	}
	if price < 1 || price > MaxPrice {
		return ErrPriceInvalid
	}
	if product.variantIndex(variantID) < 0 {
		return ErrVariantNotFound
	}
	revision.prices = append(slices.DeleteFunc(revision.prices, func(proposal PriceProposal) bool { return proposal.VariantID == variantID }),
		PriceProposal{VariantID: variantID, Price: price})
	revision.status = RevisionStatusDraft
	return nil
}

// StageSafety đặt hồ sơ an toàn đề xuất (kiểm như Product.SetSafety); bản bị từ chối quay về nháp.
// Lỗi: ErrRevisionLocked, ErrUsageInvalid, ErrClaimInvalid, ErrClaimEvidenceMissing.
func (revision *ProductRevision) StageSafety(usage []LocalizedText, claims []SafetyClaim) error {
	if revision.locked() {
		return ErrRevisionLocked
	}
	cleanUsage, cleanClaims, err := cleanSafety(usage, claims)
	if err != nil {
		return err
	}
	revision.safety = &SafetyProposal{Usage: cleanUsage, Claims: cleanClaims}
	revision.status = RevisionStatusDraft
	return nil
}

// Submit gửi duyệt bản nháp/bị từ chối có ít nhất một thay đổi, ghi nhận ProductRevisionChanged. Lỗi: ErrRevisionTransitionInvalid.
func (revision *ProductRevision) Submit(actor string) error {
	if revision.status != RevisionStatusDraft && revision.status != RevisionStatusRejected || len(revision.prices) == 0 && revision.safety == nil {
		return ErrRevisionTransitionInvalid
	}
	revision.status, revision.submittedBy = RevisionStatusInReview, actor
	revision.recordChange(actor, "")
	return nil
}

// Approve duyệt bản đang chờ và áp vào product (giá ghi lịch sử với người tạo bản sửa, hồ sơ an toàn thay trọn), ghi nhận
// ProductRevisionChanged. Lỗi (product có thể đã đổi một phần, app huỷ transaction): ErrRevisionTransitionInvalid,
// ErrSameActor, lỗi của Product.SetVariantPrice/SetSafety.
func (revision *ProductRevision) Approve(product *Product, actor string, now time.Time) error {
	if revision.status != RevisionStatusInReview || product.ID() != revision.productID {
		return ErrRevisionTransitionInvalid
	}
	if revision.submittedBy == actor {
		return ErrSameActor
	}
	for _, proposal := range revision.prices {
		if _, err := product.SetVariantPrice(proposal.VariantID, proposal.Price, revision.createdBy, now); err != nil {
			return err
		}
	}
	if revision.safety != nil {
		if err := product.SetSafety(revision.safety.Usage, revision.safety.Claims); err != nil {
			return err
		}
	}
	revision.status = RevisionStatusApplied
	revision.recordChange(actor, "")
	return nil
}

// Reject từ chối bản đang chờ với lý do bắt buộc (trim, tối đa ReasonMaxLength), ghi nhận ProductRevisionChanged.
// Lỗi: ErrRevisionTransitionInvalid, ErrReasonRequired, ErrSameActor.
func (revision *ProductRevision) Reject(actor, reason string) error {
	if revision.status != RevisionStatusInReview {
		return ErrRevisionTransitionInvalid
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > ReasonMaxLength {
		return ErrReasonRequired
	}
	if revision.submittedBy == actor {
		return ErrSameActor
	}
	revision.status, revision.rejectReason = RevisionStatusRejected, reason
	revision.recordChange(actor, reason)
	return nil
}

func (revision *ProductRevision) recordChange(actor, reason string) {
	revision.record("ProductRevisionChanged", ProductRevisionAggregateType, revision.id, ProductRevisionPayload{ProductID: revision.productID,
		RevisionID: revision.id, Status: revision.status, Actor: actor, Reason: reason})
}

// ID trả định danh.
func (revision *ProductRevision) ID() string { return revision.id }

// ProductID trả sản phẩm của bản sửa.
func (revision *ProductRevision) ProductID() string { return revision.productID }

// Status trả trạng thái.
func (revision *ProductRevision) Status() string { return revision.status }

// CreatedBy trả người tạo bản sửa (ghi vào lịch sử giá khi áp).
func (revision *ProductRevision) CreatedBy() string { return revision.createdBy }

// SubmittedBy trả người gửi duyệt gần nhất; rỗng = chưa gửi.
func (revision *ProductRevision) SubmittedBy() string { return revision.submittedBy }

// RejectReason trả lý do từ chối gần nhất; rỗng = không có.
func (revision *ProductRevision) RejectReason() string { return revision.rejectReason }

// Prices trả giá đề xuất (bản sao).
func (revision *ProductRevision) Prices() []PriceProposal { return slices.Clone(revision.prices) }

// Safety trả hồ sơ an toàn đề xuất; nil = không đổi.
func (revision *ProductRevision) Safety() *SafetyProposal { return revision.safety }

// Version trả phiên bản đã lưu (optimistic concurrency).
func (revision *ProductRevision) Version() int64 { return revision.version }
