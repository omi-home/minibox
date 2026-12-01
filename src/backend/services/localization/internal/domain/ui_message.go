package domain

import (
	"regexp"
	"time"
	"unicode/utf8"
)

// MessageTextMaxLength là số ký tự tối đa của nội dung chuỗi (khớp CHECK của ui_message.draft_text/published_text).
const MessageTextMaxLength = 10000

// namespacePattern và keyPattern khớp CHECK của ui_message.namespace và ui_message.key.
var (
	namespacePattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
	keyPattern       = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,200}$`)
)

// IsValidNamespace báo namespace (shop, admin, common…) có đúng dạng không.
func IsValidNamespace(namespace string) bool { return namespacePattern.MatchString(namespace) }

// IsValidKey báo key chuỗi (cart.title) có đúng dạng không.
func IsValidKey(key string) bool { return keyPattern.MatchString(key) }

// IsValidMessageText báo nội dung có 1..MessageTextMaxLength ký tự không.
func IsValidMessageText(text string) bool {
	length := utf8.RuneCountInString(text)
	return length > 0 && length <= MessageTextMaxLength
}

// UIMessage là chuỗi giao diện của một (namespace, key, locale) (bảng ui_message): sửa vào bản nháp, xuất bản chép sang bản
// công khai (BFF chỉ đọc bản này). Nội dung là văn bản thuần (có thể có placeholder như {count}), không phải HTML.
type UIMessage struct {
	id            string
	namespace     string
	key           string
	localeCode    string
	draftText     string
	publishedText string
	publishedAt   time.Time // zero = chưa xuất bản lần nào
	updatedAt     time.Time
	version       int64
}

// NewUIMessage tạo chuỗi mới ở dạng nháp với id (UUIDv7 do app sinh) lúc now. Locale phải tồn tại: app kiểm.
// Lỗi: ErrMessageKeyInvalid, ErrLocaleCodeInvalid, ErrMessageTextInvalid.
func NewUIMessage(id, namespace, key, localeCode, text string, now time.Time) (*UIMessage, error) {
	if !IsValidNamespace(namespace) || !IsValidKey(key) {
		return nil, ErrMessageKeyInvalid
	}
	if !IsValidLocaleCode(localeCode) {
		return nil, ErrLocaleCodeInvalid
	}
	if !IsValidMessageText(text) {
		return nil, ErrMessageTextInvalid
	}
	return &UIMessage{id: id, namespace: namespace, key: key, localeCode: localeCode, draftText: text, updatedAt: now}, nil
}

// RestoreUIMessage dựng lại chuỗi đã lưu; publishedAt zero = chưa xuất bản. Chỉ repository ở tầng store dùng.
func RestoreUIMessage(id, namespace, key, localeCode, draftText, publishedText string, publishedAt, updatedAt time.Time, version int64) *UIMessage {
	return &UIMessage{id: id, namespace: namespace, key: key, localeCode: localeCode, draftText: draftText,
		publishedText: publishedText, publishedAt: publishedAt, updatedAt: updatedAt, version: version}
}

// Edit sửa bản nháp lúc now; bản công khai không đổi tới khi Publish. Lỗi: ErrMessageTextInvalid (chuỗi giữ nguyên).
func (message *UIMessage) Edit(text string, now time.Time) error {
	if !IsValidMessageText(text) {
		return ErrMessageTextInvalid
	}
	message.draftText, message.updatedAt = text, now
	return nil
}

// Publish chép bản nháp sang bản công khai lúc now nếu có thay đổi; trả false (không đổi gì) khi không có gì mới.
func (message *UIMessage) Publish(now time.Time) bool {
	if !message.HasPendingChanges() {
		return false
	}
	message.publishedText, message.publishedAt = message.draftText, now
	return true
}

// HasPendingChanges báo bản nháp khác bản đã xuất bản (hoặc chưa xuất bản lần nào).
func (message *UIMessage) HasPendingChanges() bool {
	return message.publishedAt.IsZero() || message.publishedText != message.draftText
}

// ID trả định danh.
func (message *UIMessage) ID() string { return message.id }

// Namespace trả nhóm chuỗi (BFF nạp theo nhóm).
func (message *UIMessage) Namespace() string { return message.namespace }

// Key trả khoá chuỗi trong nhóm.
func (message *UIMessage) Key() string { return message.key }

// LocaleCode trả mã locale của bản dịch.
func (message *UIMessage) LocaleCode() string { return message.localeCode }

// DraftText trả bản nháp đang sửa.
func (message *UIMessage) DraftText() string { return message.draftText }

// PublishedText trả bản đã xuất bản; chỉ có nghĩa khi PublishedAt khác zero.
func (message *UIMessage) PublishedText() string { return message.publishedText }

// PublishedAt trả thời điểm xuất bản gần nhất; zero = chưa xuất bản.
func (message *UIMessage) PublishedAt() time.Time { return message.publishedAt }

// UpdatedAt trả thời điểm sửa nháp gần nhất.
func (message *UIMessage) UpdatedAt() time.Time { return message.updatedAt }

// Version trả phiên bản đã lưu (optimistic concurrency); repository tăng khi cập nhật.
func (message *UIMessage) Version() int64 { return message.version }
