// Package domain là nghiệp vụ thuần của service content: aggregate MediaImage (ảnh công khai, spec §7.1, BRD §5.1) và mã lỗi.
// Chỉ import stdlib + pkg thuần.
package domain

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Trạng thái ảnh (giá trị cột media_image.status): pending → processing (client báo xong) → ready | rejected.
const (
	// MediaPending: đã cấp presigned PUT, chờ client tải lên và báo xong.
	MediaPending = "pending"
	// MediaProcessing: client báo xong, đang kiểm (định dạng thật, ClamAV) và xử lý ảnh nền.
	MediaProcessing = "processing"
	// MediaReady: đã sinh các bản công khai; dùng được.
	MediaReady = "ready"
	// MediaRejected: không đạt kiểm hoặc không giải mã được.
	MediaRejected = "rejected"
)

// Giới hạn của ảnh gốc (khớp CHECK ở media_image).
const (
	// MediaMaxBytes là dung lượng tối đa của ảnh gốc (20 MiB).
	MediaMaxBytes int64 = 20 << 20
	// MediaFileNameMaxLength là độ dài tối đa (ký tự) của tên file gốc.
	MediaFileNameMaxLength = 255
)

// MediaImageAggregateType là AggregateType của mọi event của MediaImage.
const MediaImageAggregateType = "MediaImage"

// contentTypes là loại ảnh gốc nhận ↔ Content-Type chuẩn client phải gửi khi PUT.
var contentTypes = map[string]string{"png": "image/png", "jpeg": "image/jpeg", "webp": "image/webp"}

// Event là việc đã xảy ra trên aggregate, app ghi mỗi event một dòng audit_log trong transaction của lệnh.
type Event struct {
	Action        string
	AggregateType string
	AggregateID   string
	Payload       any
}

// MediaImagePayload là payload audit của event MediaImage.
type MediaImagePayload struct {
	MediaID string `json:"mediaId"`
}

// MediaImage là ảnh công khai tải qua presigned PUT vào quarantine/ của bucket content-media, kiểm rồi mã hoá lại thành
// các bản công khai (bảng media_image). Key lưu trữ suy ra từ id, không nhận từ client.
type MediaImage struct {
	id           string
	fileName     string
	kind         string
	declaredSize int64
	status       string
	createdBy    string
	createdAt    time.Time
	updatedAt    time.Time
	version      int64
	pending      []Event
}

// NewMediaImage tạo ảnh id (UUIDv7 do app sinh) chờ client tải lên. fileName 1..MediaFileNameMaxLength ký tự, không chứa ký
// tự điều khiển, '/', '\'; contentType là image/png, image/jpeg hoặc image/webp (không phân hoa thường); size
// 1..MediaMaxBytes. Lỗi: ErrMediaFileNameInvalid, ErrMediaTypeNotAllowed, ErrMediaSizeInvalid.
func NewMediaImage(id, fileName, contentType string, size int64, createdBy string, now time.Time) (*MediaImage, error) {
	if strings.TrimSpace(fileName) == "" || utf8.RuneCountInString(fileName) > MediaFileNameMaxLength ||
		strings.ContainsFunc(fileName, func(character rune) bool {
			return unicode.IsControl(character) || character == '/' || character == '\\'
		}) {
		return nil, ErrMediaFileNameInvalid
	}
	kind := ""
	for candidate, standard := range contentTypes {
		if strings.EqualFold(standard, contentType) {
			kind = candidate
		}
	}
	if kind == "" {
		return nil, ErrMediaTypeNotAllowed
	}
	if size <= 0 || size > MediaMaxBytes {
		return nil, ErrMediaSizeInvalid
	}
	return &MediaImage{id: id, fileName: fileName, kind: kind, declaredSize: size, status: MediaPending, createdBy: createdBy,
		createdAt: now, updatedAt: now}, nil
}

// RestoreMediaImage dựng lại ảnh đã lưu; chỉ repository ở tầng store dùng, không kiểm lại bất biến.
func RestoreMediaImage(id, fileName, kind string, declaredSize int64, status, createdBy string, createdAt, updatedAt time.Time,
	version int64) *MediaImage {
	return &MediaImage{id: id, fileName: fileName, kind: kind, declaredSize: declaredSize, status: status, createdBy: createdBy,
		createdAt: createdAt, updatedAt: updatedAt, version: version}
}

// Complete ghi nhận client đã tải xong: chuyển sang MediaProcessing và ghi nhận event MediaUploadCompleted (bước nền nhặt ảnh
// ở trạng thái này để kiểm + xử lý). Đang xử lý thì không đổi gì (changed = false, gọi lặp an toàn). Đã có kết quả trả
// ErrMediaAlreadyProcessed.
func (image *MediaImage) Complete(now time.Time) (changed bool, err error) {
	switch image.status {
	case MediaProcessing:
		return false, nil
	case MediaPending:
	default:
		return false, ErrMediaAlreadyProcessed
	}
	image.status, image.updatedAt = MediaProcessing, now
	image.pending = append(image.pending, Event{Action: "MediaUploadCompleted", AggregateType: MediaImageAggregateType, AggregateID: image.id,
		Payload: MediaImagePayload{MediaID: image.id}})
	return true, nil
}

// PullEvents trả các event đã ghi nhận và xoá danh sách (app ghi audit một lần).
func (image *MediaImage) PullEvents() []Event {
	pending := image.pending
	image.pending = nil
	return pending
}

// QuarantineKey trả key client tải lên (quarantine/{id}); chỉ public/ của bucket ra ngoài qua Caddy.
func (image *MediaImage) QuarantineKey() string { return "quarantine/" + image.id }

// ID trả định danh.
func (image *MediaImage) ID() string { return image.id }

// FileName trả tên file gốc (chỉ để hiển thị, không dùng làm key).
func (image *MediaImage) FileName() string { return image.fileName }

// Kind trả loại đã khai (png, jpeg, webp), đối chiếu với định dạng thật khi kiểm.
func (image *MediaImage) Kind() string { return image.kind }

// ContentType trả Content-Type chuẩn của Kind, client phải gửi đúng khi PUT (nằm trong chữ ký presigned).
func (image *MediaImage) ContentType() string { return contentTypes[image.kind] }

// DeclaredSize trả dung lượng đã khai (byte).
func (image *MediaImage) DeclaredSize() int64 { return image.declaredSize }

// Status trả trạng thái.
func (image *MediaImage) Status() string { return image.status }

// CreatedBy trả id người tải.
func (image *MediaImage) CreatedBy() string { return image.createdBy }

// CreatedAt trả lúc tạo.
func (image *MediaImage) CreatedAt() time.Time { return image.createdAt }

// UpdatedAt trả lúc đổi trạng thái gần nhất.
func (image *MediaImage) UpdatedAt() time.Time { return image.updatedAt }

// Version trả phiên bản đã lưu (optimistic concurrency).
func (image *MediaImage) Version() int64 { return image.version }
