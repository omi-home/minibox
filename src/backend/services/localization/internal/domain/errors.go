package domain

import (
	"fmt"

	"minibox/pkg/apperr"
)

// Mã lỗi ổn định của service localization (mã không đổi giữa các phiên bản); BFF ánh xạ Code sang thông báo theo locale.
var (
	// ErrLocaleCodeInvalid: mã locale không theo dạng BCP 47 được hỗ trợ (codePattern).
	ErrLocaleCodeInvalid = apperr.New(apperr.Validation, "Localization.LocaleCodeInvalid",
		"Mã ngôn ngữ phải theo BCP 47, ví dụ vi, en, zh-Hant.")
	// ErrLocaleNameInvalid: tên locale rỗng hoặc dài quá LocaleNameMaxLength ký tự.
	ErrLocaleNameInvalid = apperr.New(apperr.Validation, "Localization.LocaleNameInvalid",
		fmt.Sprintf("Tên ngôn ngữ không được rỗng và tối đa %d ký tự.", LocaleNameMaxLength))
	// ErrLocaleFallbackInvalid: locale fallback trùng chính nó hoặc sai dạng.
	ErrLocaleFallbackInvalid = apperr.New(apperr.Validation, "Localization.LocaleFallbackInvalid",
		"Ngôn ngữ dự phòng phải khác ngôn ngữ đang sửa và theo BCP 47.")
	// ErrLocaleFallbackNotFound: locale fallback không tồn tại.
	ErrLocaleFallbackNotFound = apperr.New(apperr.Validation, "Localization.LocaleFallbackNotFound", "Ngôn ngữ dự phòng không tồn tại.")
	// ErrLocaleFallbackCycle: fallback tạo vòng (ja → ko → ja).
	ErrLocaleFallbackCycle = apperr.New(apperr.Validation, "Localization.LocaleFallbackCycle", "Ngôn ngữ dự phòng tạo vòng lặp.")
	// ErrDefaultLocaleLocked: tắt hoặc đặt fallback cho locale mặc định.
	ErrDefaultLocaleLocked = apperr.New(apperr.Failure, "Localization.DefaultLocaleLocked",
		fmt.Sprintf("Ngôn ngữ mặc định '%s' luôn bật và không có ngôn ngữ dự phòng.", DefaultLocale))
	// ErrLocaleNotFound: không có locale (với API công khai: hoặc locale đang tắt).
	ErrLocaleNotFound = apperr.New(apperr.NotFound, "Localization.LocaleNotFound", "Không có ngôn ngữ này.")
	// ErrLocaleExists: tạo locale trùng mã.
	ErrLocaleExists = apperr.New(apperr.Conflict, "Localization.LocaleExists", "Ngôn ngữ đã tồn tại.")
	// ErrMessageKeyInvalid: namespace hoặc key của chuỗi sai dạng.
	ErrMessageKeyInvalid = apperr.New(apperr.Validation, "Localization.MessageKeyInvalid",
		"Namespace dạng a-z0-9_.- (tối đa 64 ký tự), key dạng A-Za-z0-9_.- (tối đa 200 ký tự).")
	// ErrMessageTextInvalid: nội dung chuỗi rỗng hoặc dài quá MessageTextMaxLength ký tự.
	ErrMessageTextInvalid = apperr.New(apperr.Validation, "Localization.MessageTextInvalid",
		fmt.Sprintf("Nội dung chuỗi không được rỗng và tối đa %d ký tự.", MessageTextMaxLength))
	// ErrMessageVersionRequired: sửa (hoặc tạo trùng) chuỗi đã có mà không gửi version đang sửa.
	ErrMessageVersionRequired = apperr.New(apperr.Conflict, "Localization.MessageVersionRequired", "Chuỗi đã tồn tại; gửi kèm version đang sửa.")
	// ErrMessageNotFound: gửi version cho chuỗi chưa tồn tại.
	ErrMessageNotFound = apperr.New(apperr.NotFound, "Localization.MessageNotFound", "Không có chuỗi này.")
	// ErrVersionConflict: bản ghi đã bị người khác sửa sau phiên bản client đang có.
	ErrVersionConflict = apperr.New(apperr.Conflict, "Localization.VersionConflict", "Dữ liệu đã thay đổi, hãy tải lại.")
)
