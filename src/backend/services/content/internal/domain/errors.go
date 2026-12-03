package domain

import (
	"fmt"

	"minibox/pkg/apperr"
)

// Mã lỗi ổn định của MediaImage (mã không đổi giữa các phiên bản); BFF ánh xạ Code sang thông báo theo locale.
var (
	// ErrMediaNotFound: không có ảnh theo id.
	ErrMediaNotFound = apperr.New(apperr.NotFound, "Media.NotFound", "Không tìm thấy ảnh.")
	// ErrMediaFileNameInvalid: tên file rỗng, quá dài hoặc chứa ký tự điều khiển/dấu phân cách đường dẫn.
	ErrMediaFileNameInvalid = apperr.New(apperr.Validation, "Media.FileNameInvalid",
		fmt.Sprintf("Tên file 1..%d ký tự, không chứa ký tự điều khiển, '/' hay '\\'.", MediaFileNameMaxLength))
	// ErrMediaTypeNotAllowed: Content-Type không phải ảnh PNG/JPEG/WebP.
	ErrMediaTypeNotAllowed = apperr.New(apperr.Validation, "Media.TypeNotAllowed", "Chỉ nhận ảnh image/png, image/jpeg, image/webp.")
	// ErrMediaSizeInvalid: dung lượng khai ngoài 1..MediaMaxBytes.
	ErrMediaSizeInvalid = apperr.New(apperr.Validation, "Media.SizeInvalid", fmt.Sprintf("Dung lượng 1..%d byte.", MediaMaxBytes))
	// ErrMediaAlreadyProcessed: ảnh đã có kết quả xử lý (ready/rejected), không báo xong lại được.
	ErrMediaAlreadyProcessed = apperr.New(apperr.Conflict, "Media.AlreadyProcessed", "Ảnh đã được xử lý; tải ảnh mới nếu cần thay.")
	// ErrMediaIDsInvalid: danh sách id ảnh công khai rỗng hoặc quá dài.
	ErrMediaIDsInvalid = apperr.New(apperr.Validation, "Media.IdsInvalid", "Cần 1..50 id ảnh.")
	// ErrVersionConflict: bản ghi đã bị lệnh khác sửa giữa lúc tải và lúc lưu.
	ErrVersionConflict = apperr.New(apperr.Conflict, "Media.VersionConflict", "Ảnh đã thay đổi, hãy thử lại.")
)
