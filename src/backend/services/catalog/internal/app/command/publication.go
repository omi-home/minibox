package command

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"

	"minibox/pkg/apperr"
	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// MaxReviewItems là số sản phẩm tối đa trong một lô duyệt.
const MaxReviewItems = 100

// ErrBatchItemFailed là mã kết quả của sản phẩm trong lô gặp lỗi không phải lỗi nghiệp vụ (thử lại riêng).
var ErrBatchItemFailed = apperr.New(apperr.Failure, "Product.BatchItemFailed", "Không xử lý được sản phẩm này; thử lại riêng.")

// Hành động của người duyệt bản sửa.
const (
	RevisionApprove = "approve"
	RevisionReject  = "reject"
)

// SubmitProductInput gửi duyệt sản phẩm (hoặc bản sửa) ở phiên bản client đang có.
type SubmitProductInput struct {
	ProductID string
	Version   int64
}

// ReviewProductInput là hành động của người duyệt (domain.ReviewActions) kèm lý do (rỗng = không có).
type ReviewProductInput struct {
	ProductID string
	Action    string
	Reason    string
	Version   int64
}

// Validate kiểm hành động thuộc domain.ReviewActions và lý do tối đa domain.ReasonMaxLength; sai trả domain.ErrValidationFailed.
func (input ReviewProductInput) Validate() error {
	return validateReview(input.Action, input.Reason, domain.ReviewActions)
}

// ReviewItem là một sản phẩm trong lô duyệt.
type ReviewItem struct {
	ProductID string
	Version   int64
}

// ReviewProductsInput là lô duyệt: một hành động và lý do cho mọi sản phẩm.
type ReviewProductsInput struct {
	Action string
	Reason string
	Items  []ReviewItem
}

// Validate kiểm hành động, lý do như ReviewProductInput và lô 1..MaxReviewItems sản phẩm không lặp; sai trả domain.ErrValidationFailed.
func (input ReviewProductsInput) Validate() error {
	if err := validateReview(input.Action, input.Reason, domain.ReviewActions); err != nil {
		return err
	}
	if len(input.Items) == 0 || len(input.Items) > MaxReviewItems {
		return domain.ErrValidationFailed
	}
	seen := make(map[string]bool, len(input.Items))
	for _, item := range input.Items {
		if seen[item.ProductID] {
			return domain.ErrValidationFailed
		}
		seen[item.ProductID] = true
	}
	return nil
}

// ReviewItemResult là kết quả một sản phẩm trong lô; lỗi mang mã ổn định, mô tả và chi tiết (vd. danh sách mã còn thiếu).
type ReviewItemResult struct {
	ProductID string
	Succeeded bool
	Code      string
	Message   string
	Details   []string
}

// ReviewRevisionInput là hành động duyệt (RevisionApprove) hoặc từ chối (RevisionReject) bản sửa đang mở.
type ReviewRevisionInput struct {
	ProductID string
	Action    string
	Reason    string
	Version   int64
}

// Validate kiểm hành động là RevisionApprove/RevisionReject và lý do tối đa domain.ReasonMaxLength; sai trả domain.ErrValidationFailed.
func (input ReviewRevisionInput) Validate() error {
	return validateReview(input.Action, input.Reason, []string{RevisionApprove, RevisionReject})
}

func validateReview(action, reason string, allowed []string) error {
	if !slices.Contains(allowed, action) || utf8.RuneCountInString(reason) > domain.ReasonMaxLength {
		return domain.ErrValidationFailed
	}
	return nil
}

// Submit gửi duyệt sản phẩm nháp/bị từ chối sau khi kiểm đủ điều kiện xuất bản. Lỗi: authz.ErrForbidden (cần
// app.PermissionProductSubmit); domain.ErrProductNotFound; Product.SubmissionIncomplete (409 kèm mã thiếu); lỗi của
// Product.Transition; domain.ErrVersionConflict.
func (handler *Products) Submit(ctx context.Context, input SubmitProductInput) error {
	return handler.transition(ctx, app.PermissionProductSubmit, input.ProductID, domain.ActionSubmit, "", input.Version)
}

// Review chạy hành động của người duyệt; duyệt/mở bán lại kiểm đủ điều kiện xuất bản trước. Lỗi: domain.ErrValidationFailed;
// authz.ErrForbidden (cần app.PermissionProductApprove); domain.ErrProductNotFound; Product.SubmissionIncomplete; lỗi của
// Product.Transition (gồm domain.ErrSameActor); domain.ErrVersionConflict.
func (handler *Products) Review(ctx context.Context, input ReviewProductInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	return handler.transition(ctx, app.PermissionProductApprove, input.ProductID, input.Action, input.Reason, input.Version)
}

// ReviewBatch duyệt từng sản phẩm trong lô, mỗi sản phẩm một transaction: sản phẩm lỗi không rollback sản phẩm khác; trả
// kết quả theo thứ tự gửi. Lỗi cả lô: domain.ErrValidationFailed; authz.ErrForbidden; ctx bị huỷ.
func (handler *Products) ReviewBatch(ctx context.Context, input ReviewProductsInput) ([]ReviewItemResult, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	if err := authz.Ensure(ctx, app.PermissionProductApprove, ""); err != nil {
		return nil, err
	}
	results := make([]ReviewItemResult, 0, len(input.Items))
	for _, item := range input.Items {
		err := handler.Review(ctx, ReviewProductInput{ProductID: item.ProductID, Action: input.Action, Reason: input.Reason, Version: item.Version})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		result := ReviewItemResult{ProductID: item.ProductID, Succeeded: err == nil}
		if err != nil {
			var appError *apperr.Error
			if !errors.As(err, &appError) {
				appError = ErrBatchItemFailed
			}
			result.Code, result.Message, result.Details = appError.Code, appError.Detail, appError.Details
		}
		results = append(results, result)
	}
	return results, nil
}

// SubmitRevision gửi duyệt bản sửa đang mở. Lỗi: authz.ErrForbidden (cần app.PermissionProductSubmit);
// domain.ErrRevisionNotFound; domain.ErrRevisionTransitionInvalid; domain.ErrVersionConflict.
func (handler *Products) SubmitRevision(ctx context.Context, input SubmitProductInput) error {
	if err := authz.Ensure(ctx, app.PermissionProductSubmit, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		revision, err := handler.revisions.GetOpenForUpdate(ctx, input.ProductID)
		if err != nil {
			return err
		}
		if err := revision.Submit(actor(ctx)); err != nil {
			return err
		}
		return handler.saveRevision(ctx, revision, input.Version)
	})
}

// ReviewRevision từ chối bản sửa, hoặc duyệt và áp vào bản đang bán (không kiểm phiên bản sản phẩm). Lỗi:
// domain.ErrValidationFailed; authz.ErrForbidden (cần app.PermissionProductApprove); domain.ErrProductNotFound;
// domain.ErrRevisionNotFound; lỗi của ProductRevision.Approve/Reject; domain.ErrSafetyInfoMissing; domain.ErrVersionConflict.
func (handler *Products) ReviewRevision(ctx context.Context, input ReviewRevisionInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionProductApprove, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, input.ProductID)
		if err != nil {
			return err
		}
		revision, err := handler.revisions.GetOpenForUpdate(ctx, input.ProductID)
		if err != nil {
			return err
		}
		if input.Action == RevisionReject {
			if err := revision.Reject(actor(ctx), input.Reason); err != nil {
				return err
			}
			return handler.saveRevision(ctx, revision, input.Version)
		}
		if err := revision.Approve(product, actor(ctx), handler.now()); err != nil {
			return err
		}
		productType, err := handler.types.GetForUpdate(ctx, product.ProductTypeID())
		if err != nil {
			return err
		}
		if product.MissingSafetyInfo(productType) {
			return domain.ErrSafetyInfoMissing
		}
		if err := handler.saveRevision(ctx, revision, input.Version); err != nil {
			return err
		}
		if err := handler.products.Update(ctx, product); err != nil {
			return err
		}
		return handler.writeProductEvents(ctx, product.PullEvents())
	})
}

func (handler *Products) transition(ctx context.Context, permission, productID, action, reason string, version int64) error {
	if err := authz.Ensure(ctx, permission, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		product, err := handler.products.GetForUpdate(ctx, productID)
		if err != nil {
			return err
		}
		if action == domain.ActionSubmit || action == domain.ActionApprove || action == domain.ActionResume {
			if err := handler.checkPublishable(ctx, product, action); err != nil {
				return err
			}
		}
		if err := product.Transition(action, actor(ctx), reason, handler.now()); err != nil {
			return err
		}
		return handler.save(ctx, product, version)
	})
}

// checkPublishable kiểm đủ điều kiện xuất bản (BR-CAT-05) khi action hợp lệ ở trạng thái hiện tại (sai luồng để Transition
// báo): Product.SubmissionGaps cộng file số thiếu hồ sơ quyền (file_rights:{id}); thiếu → domain.SubmissionIncomplete.
func (handler *Products) checkPublishable(ctx context.Context, product *domain.Product, action string) error {
	if !product.Allows(action) {
		return nil
	}
	productType, err := handler.types.GetForUpdate(ctx, product.ProductTypeID())
	if err != nil {
		return err
	}
	hasMedia, err := handler.evidence.HasMedia(ctx, product.ID())
	if err != nil {
		return err
	}
	gaps := product.SubmissionGaps(productType, hasMedia)
	files, err := handler.files.ListByProduct(ctx, product.ID())
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.PublishBlocked(handler.now()) {
			gaps = append(gaps, "file_rights:"+file.ID())
		}
	}
	if len(gaps) > 0 {
		return domain.SubmissionIncomplete(gaps)
	}
	return nil
}

func (handler *Products) saveRevision(ctx context.Context, revision *domain.ProductRevision, version int64) error {
	if revision.Version() != version {
		return domain.ErrVersionConflict
	}
	if err := handler.revisions.Update(ctx, revision); err != nil {
		return err
	}
	return writeEvents(ctx, revision.PullEvents())
}
