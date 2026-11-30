// Package domain chứa aggregate của service sample: bất biến và chuyển trạng thái, không I/O (spec §5.1).
// Chỉ import stdlib và pkg thuần (apperr, money, quantity).
package domain

import (
	"strings"
	"unicode/utf8"
)

// NameMaxLength là số ký tự tối đa của tên sample.
const NameMaxLength = 200

// Sample là aggregate mẫu. Trường không export: chỉ đổi qua method để giữ bất biến (tên đã trim, 1..NameMaxLength ký tự).
type Sample struct {
	id      string
	name    string
	version int32
}

// NewSample tạo sample mới với id (UUIDv7 do app sinh) và name. Trả ErrNameInvalid nếu tên rỗng sau trim hoặc quá dài.
func NewSample(id, name string) (*Sample, error) {
	name, err := validName(name)
	if err != nil {
		return nil, err
	}
	return &Sample{id: id, name: name, version: 1}, nil
}

// RestoreSample dựng lại sample đã lưu; chỉ repository ở tầng store dùng, không kiểm lại bất biến.
func RestoreSample(id, name string, version int32) *Sample {
	return &Sample{id: id, name: name, version: version}
}

// Rename đổi tên. Trả ErrNameInvalid nếu tên mới không hợp lệ (sample giữ nguyên).
func (sample *Sample) Rename(name string) error {
	name, err := validName(name)
	if err != nil {
		return err
	}
	sample.name = name
	return nil
}

// ID trả định danh của sample.
func (sample *Sample) ID() string { return sample.id }

// Name trả tên hiện tại.
func (sample *Sample) Name() string { return sample.name }

// Version trả phiên bản đã lưu (optimistic concurrency); repository tăng khi cập nhật.
func (sample *Sample) Version() int32 { return sample.version }

func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > NameMaxLength {
		return "", ErrNameInvalid
	}
	return name, nil
}
