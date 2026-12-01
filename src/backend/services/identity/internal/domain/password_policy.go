package domain

import (
	_ "embed"
	"strings"
	"unicode/utf8"
)

// Chính sách mật khẩu (spec §3.1).
const (
	// PasswordMinLength là số ký tự tối thiểu.
	PasswordMinLength = 10
	// PasswordMaxLength chặn băm chuỗi cực dài (DoS); áp dụng cả lúc đăng ký lẫn đăng nhập.
	PasswordMaxLength = 128
)

// commonPasswordList là mật khẩu phổ biến ≥ 10 ký tự, chữ thường, mỗi dòng một mục (lọc từ SecLists
// 100k-most-used-passwords-NCSC + vài mục tiếng Việt); kiểm offline.
//
//go:embed common-passwords.txt
var commonPasswordList string

var commonPasswords = func() map[string]struct{} {
	set := map[string]struct{}{}
	for _, line := range strings.Split(commonPasswordList, "\n") {
		if line = strings.TrimRight(line, "\r"); line != "" {
			set[line] = struct{}{}
		}
	}
	return set
}()

// ValidatePassword kiểm mật khẩu mới trước khi băm: PasswordMinLength..PasswordMaxLength ký tự và không thuộc danh sách phổ
// biến (không phân biệt hoa thường). Trả ErrPasswordTooShort, ErrPasswordTooLong hoặc ErrPasswordTooCommon.
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < PasswordMinLength {
		return ErrPasswordTooShort
	}
	if length > PasswordMaxLength {
		return ErrPasswordTooLong
	}
	if _, common := commonPasswords[strings.ToLower(password)]; common {
		return ErrPasswordTooCommon
	}
	return nil
}
