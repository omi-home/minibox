// Package apperr định nghĩa lỗi nghiệp vụ có mã ổn định (spec §5.3, §5.4).
//
// Domain và app trả *Error thay vì panic; lỗi hạ tầng bọc bằng fmt.Errorf("…: %w", err).
// Gói thuần, không biết HTTP: ánh xạ sang ProblemDetails RFC 9457 nằm ở httpx.
package apperr

// Kind là loại lỗi; tầng giao tiếp (httpx) quyết định mã trả về theo Kind.
type Kind string

// Các loại lỗi.
const (
	// Validation: dữ liệu vào sai.
	Validation Kind = "validation"
	// Unauthorized: chưa xác thực hoặc token sai.
	Unauthorized Kind = "unauthorized"
	// StepUpRequired: cần xác thực lại gần đây có MFA (spec §3.5).
	StepUpRequired Kind = "step_up_required"
	// Forbidden: đã xác thực nhưng không có quyền.
	Forbidden Kind = "forbidden"
	// NotFound: không có bản ghi (hoặc người gọi không được biết là có).
	NotFound Kind = "not_found"
	// Conflict: xung đột phiên bản, trùng khoá.
	Conflict Kind = "conflict"
	// Failure: vi phạm quy tắc nghiệp vụ.
	Failure Kind = "failure"
)

// Error là lỗi nghiệp vụ.
type Error struct {
	// Code ổn định (vd. "identity.email_taken") để client/BFF ánh xạ thông báo theo locale.
	Code string
	// Kind là loại lỗi.
	Kind Kind
	// Detail là câu cho người đọc, không chứa dữ liệu nhạy cảm.
	Detail string
	// Details tuỳ chọn liệt kê lỗi từng trường.
	Details []string
}

func (appError *Error) Error() string { return appError.Code + ": " + appError.Detail }

// New tạo lỗi loại kind với mã code và mô tả detail.
func New(kind Kind, code, detail string) *Error {
	return &Error{Code: code, Kind: kind, Detail: detail}
}
