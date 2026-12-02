// Package domain chứa aggregate của service localization (spec §6.6): Locale (ngôn ngữ cấu hình được, chuỗi fallback) và
// UIMessage (chuỗi giao diện nháp → xuất bản). Bất biến và chuyển trạng thái, không I/O; chỉ import stdlib và pkg thuần.
package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// DefaultLocale là locale mặc định và fallback cuối của mọi chuỗi fallback; luôn bật, không có fallback.
const DefaultLocale = "vi"

// LocaleNameMaxLength là số ký tự tối đa của tên locale (khớp CHECK của locale.name).
const LocaleNameMaxLength = 100

// codePattern khớp CHECK của cột locale.code (services/localization/database/tables/locale.sql): vi, en, zh-Hant, pt-BR.
var codePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// IsValidLocaleCode báo code có đúng dạng BCP 47 được hỗ trợ không.
func IsValidLocaleCode(code string) bool { return codePattern.MatchString(code) }

// Locale là ngôn ngữ cấu hình được (bảng locale); định danh là mã BCP 47 vì bản dịch ở mọi service khoá theo mã này.
// Bất biến: mã hợp lệ, tên đã trim 1..LocaleNameMaxLength ký tự, fallback khác chính nó; DefaultLocale luôn bật và không fallback.
// Fallback tồn tại và không tạo vòng cần đọc các locale khác: kiểm bằng ValidateFallback.
type Locale struct {
	code         string
	name         string
	enabled      bool
	sortOrder    int32
	fallbackCode string
	version      int64
}

// NewLocale tạo locale mới ở trạng thái tắt (bật bằng Update khi bản dịch sẵn sàng). fallbackCode rỗng = rơi về DefaultLocale.
// Lỗi: ErrLocaleCodeInvalid, ErrLocaleNameInvalid, ErrLocaleFallbackInvalid.
func NewLocale(code, name string, sortOrder int32, fallbackCode string) (*Locale, error) {
	if !IsValidLocaleCode(code) {
		return nil, ErrLocaleCodeInvalid
	}
	name, err := checkLocale(code, name, fallbackCode)
	if err != nil {
		return nil, err
	}
	return &Locale{code: code, name: name, sortOrder: sortOrder, fallbackCode: fallbackCode}, nil
}

// RestoreLocale dựng lại locale đã lưu; chỉ repository ở tầng store dùng, không kiểm lại bất biến.
func RestoreLocale(code, name string, enabled bool, sortOrder int32, fallbackCode string, version int64) *Locale {
	return &Locale{code: code, name: name, enabled: enabled, sortOrder: sortOrder, fallbackCode: fallbackCode, version: version}
}

// Update sửa tên, bật/tắt, thứ tự, fallback (rỗng = DefaultLocale); lỗi thì locale giữ nguyên.
// Lỗi: ErrLocaleNameInvalid, ErrLocaleFallbackInvalid, ErrDefaultLocaleLocked.
func (locale *Locale) Update(name string, enabled bool, sortOrder int32, fallbackCode string) error {
	name, err := checkLocale(locale.code, name, fallbackCode)
	if err != nil {
		return err
	}
	if locale.code == DefaultLocale && (!enabled || fallbackCode != "") {
		return ErrDefaultLocaleLocked
	}
	locale.name, locale.enabled, locale.sortOrder, locale.fallbackCode = name, enabled, sortOrder, fallbackCode
	return nil
}

// Code trả mã BCP 47.
func (locale *Locale) Code() string { return locale.code }

// Name trả tên tự gọi (Tiếng Việt, English).
func (locale *Locale) Name() string { return locale.name }

// Enabled báo locale đang bật cho người dùng chọn.
func (locale *Locale) Enabled() bool { return locale.enabled }

// SortOrder trả thứ tự hiển thị trong bộ chọn ngôn ngữ (nhỏ trước).
func (locale *Locale) SortOrder() int32 { return locale.sortOrder }

// FallbackCode trả locale rơi về khi thiếu bản dịch; rỗng = rơi thẳng về DefaultLocale.
func (locale *Locale) FallbackCode() string { return locale.fallbackCode }

// Version trả phiên bản đã lưu (optimistic concurrency); repository tăng khi cập nhật.
func (locale *Locale) Version() int64 { return locale.version }

// checkLocale kiểm tên và fallback của locale code, trả tên đã trim.
func checkLocale(code, name, fallbackCode string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > LocaleNameMaxLength {
		return "", ErrLocaleNameInvalid
	}
	if fallbackCode == code || fallbackCode != "" && !IsValidLocaleCode(fallbackCode) {
		return "", ErrLocaleFallbackInvalid
	}
	return name, nil
}
