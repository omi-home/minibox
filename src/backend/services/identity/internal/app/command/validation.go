package command

import (
	"unicode/utf8"

	"minibox/pkg/apperr"
	"minibox/services/identity/internal/domain"
)

// ValidationFailedCode là mã lỗi dữ liệu vào sai hình thức (giữ mã ValidationBehavior của bản .NET).
const ValidationFailedCode = "Validation.Failed"

// invalid trả lỗi ValidationFailedCode mô tả detail (chỉ nói về input của chính client).
func invalid(detail string) *apperr.Error {
	return apperr.New(apperr.Validation, ValidationFailedCode, detail)
}

// Độ dài tối đa của trường nhận từ request, chặn chuỗi cực dài trước khi băm/tra DB.
const (
	tokenMaxLength = 64
	codeMaxLength  = 16
	// mfaCodeMaxLength: mã TOTP 6 số, mã khôi phục 16 ký tự kèm dấu ngăn.
	mfaCodeMaxLength = 64
	// roleCodeMaxLength: mã vai trò và phạm vi.
	roleCodeMaxLength = 64
	providerMaxLength = 32
)

// tooLong cho biết value dài hơn maxLength ký tự.
func tooLong(value string, maxLength int) bool { return utf8.RuneCountInString(value) > maxLength }

// normalizedIP kiểm ip do BFF gửi, trả dạng khoá đếm (domain.NormalizeIP) hoặc lỗi ValidationFailedCode.
func normalizedIP(ip string) (string, error) {
	normalized, ok := domain.NormalizeIP(ip)
	if !ok {
		return "", invalid("IP không hợp lệ.")
	}
	return normalized, nil
}

// validEmailInput kiểm email nhận từ request: không rỗng, tối đa domain.IdentifierMaxLength ký tự.
func validEmailInput(email string) error {
	if email == "" || tooLong(email, domain.IdentifierMaxLength) {
		return invalid("Email không hợp lệ.")
	}
	return nil
}
