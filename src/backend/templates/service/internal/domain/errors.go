package domain

import "minibox/pkg/apperr"

// Mã lỗi ổn định của service sample; BFF ánh xạ Code sang thông báo theo locale.
var (
	// ErrNameInvalid: tên rỗng hoặc dài quá NameMaxLength ký tự.
	ErrNameInvalid = apperr.New(apperr.Validation, "sample.name_invalid", "Tên phải có 1–200 ký tự.")
	// ErrSampleNotFound: không có sample với id đã cho.
	ErrSampleNotFound = apperr.New(apperr.NotFound, "sample.not_found", "Không tìm thấy sample.")
	// ErrVersionConflict: sample đã bị người khác sửa sau phiên bản client đang có.
	ErrVersionConflict = apperr.New(apperr.Conflict, "sample.version_conflict", "Sample đã thay đổi, hãy tải lại.")
)
