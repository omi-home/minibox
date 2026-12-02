package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Giới hạn hồ sơ và sổ địa chỉ (#517); khớp CHECK của bảng account và address.
const (
	// FullNameMaxLength là số ký tự tối đa của họ tên và tên người nhận.
	FullNameMaxLength = 100
	// AddressLineMaxLength là số ký tự tối đa của số nhà/đường.
	AddressLineMaxLength = 200
	// AdministrativeUnitMaxLength là số ký tự tối đa của phường/xã và tỉnh/thành.
	AdministrativeUnitMaxLength = 100
	// MaxAddressesPerAccount là số địa chỉ tối đa trong sổ địa chỉ của một tài khoản.
	MaxAddressesPerAccount = 20
)

// FullName trả họ tên của tài khoản (rỗng = chưa nhập).
func (account *Account) FullName() string { return account.state.FullName }

// Phone trả số điện thoại liên hệ đã chuẩn hoá (rỗng = chưa nhập).
func (account *Account) Phone() string { return account.state.Phone }

// ChangeProfile đổi họ tên và số điện thoại liên hệ; chuỗi rỗng = xoá. Họ tên được cắt khoảng trắng, số điện thoại chuẩn hoá
// bằng NormalizePhone. Ghi AccountProfileChanged khi có thay đổi. Lỗi ErrInvalidFullName, ErrInvalidPhone.
func (account *Account) ChangeProfile(fullName, phone string) error {
	fullName = strings.TrimSpace(fullName)
	if fullName != "" && !validText(fullName, FullNameMaxLength) {
		return ErrInvalidFullName
	}
	if phone = strings.TrimSpace(phone); phone != "" {
		normalized, ok := NormalizePhone(phone)
		if !ok {
			return ErrInvalidPhone
		}
		phone = normalized
	}
	if fullName == account.state.FullName && phone == account.state.Phone {
		return nil
	}
	account.state.FullName, account.state.Phone = fullName, phone
	account.raise(ActionAccountProfileChanged, account.idPayload())
	return nil
}

// HasPassword cho biết tài khoản đã có mật khẩu (tài khoản chỉ đăng nhập xã hội thì chưa).
func (account *Account) HasPassword() bool { return account.state.PasswordHash != "" }

// ChangePassword thay bản băm mật khẩu sau khi tầng app đã kiểm mật khẩu hiện tại; huỷ link đặt lại mật khẩu đang chờ (link cũ
// không còn dùng được sau khi chủ tài khoản tự đổi). Ghi PasswordChanged.
func (account *Account) ChangePassword(passwordHash string) {
	account.state.PasswordHash = passwordHash
	account.state.PasswordReset = nil
	account.raise(ActionPasswordChanged, account.idPayload())
}

// NormalizePhone bỏ khoảng trắng, dấu chấm, gạch ngang của số điện thoại; ok = false khi không còn 8–15 chữ số (có thể có + đầu).
func NormalizePhone(phone string) (string, bool) {
	if !phonePattern.MatchString(phone) {
		return "", false
	}
	normalized := strings.NewReplacer(" ", "", ".", "", "-", "").Replace(phone)
	digits := strings.TrimPrefix(normalized, "+")
	if len(digits) < 8 || len(digits) > 15 {
		return "", false
	}
	return normalized, true
}

// validText cho biết value (đã cắt khoảng trắng) có 1..maxLength ký tự và không chứa ký tự điều khiển.
func validText(value string, maxLength int) bool {
	if value == "" || utf8.RuneCountInString(value) > maxLength || !utf8.ValidString(value) {
		return false
	}
	return strings.IndexFunc(value, unicode.IsControl) < 0
}
