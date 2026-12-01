package domain

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Trạng thái upload (giá trị cột file_upload.status): pending → scanning (client báo xong) → ready | rejected.
const (
	UploadPending  = "pending"
	UploadScanning = "scanning"
	UploadReady    = "ready"
	UploadRejected = "rejected"
)

// Mục đích upload (giá trị cột file_upload.purpose), quyết định bucket và loại file nhận.
const (
	// UploadPurposePrintFile: file in (STL, 3MF, STEP), bucket catalog-files.
	UploadPurposePrintFile = "print_file"
	// UploadPurposeEvidence: tệp căn cứ cho tuyên bố an toàn/nguồn quyền (PNG, JPEG, PDF), bucket catalog-evidence.
	UploadPurposeEvidence = "evidence"
)

// Lý do từ chối khi kiểm quarantine (giá trị cột file_upload.reject_reason).
const (
	// RejectMissing: chưa có file ở quarantine (client chưa PUT hoặc PUT lỗi).
	RejectMissing = "missing"
	// RejectSizeMismatch: dung lượng thật khác dung lượng đã khai.
	RejectSizeMismatch = "size_mismatch"
	// RejectFormatMismatch: định dạng thật khác loại đã khai.
	RejectFormatMismatch = "format_mismatch"
	// RejectInfected: bộ quét mã độc phát hiện mã độc.
	RejectInfected = "infected"
)

// Giới hạn của upload (khớp CHECK ở file_upload).
const (
	// UploadMaxBytes là dung lượng tối đa (100 MiB); clamd StreamMaxLength phải ≥ giá trị này.
	UploadMaxBytes int64 = 100 << 20
	// UploadFileNameMaxLength là độ dài tối đa của tên file gốc.
	UploadFileNameMaxLength = 255
	// SignatureHeaderLength là số byte đầu DetectKind cần đọc.
	SignatureHeaderLength = 512
)

// FileUploadAggregateType là AggregateType của mọi event của FileUpload.
const FileUploadAggregateType = "FileUpload"

// contentTypes là loại file hỗ trợ ↔ Content-Type chuẩn.
var contentTypes = map[string]string{
	"stl": "model/stl", "3mf": "model/3mf", "step": "model/step",
	"png": "image/png", "jpeg": "image/jpeg", "webp": "image/webp", "pdf": "application/pdf",
}

// purposeKinds là loại file nhận theo mục đích.
var purposeKinds = map[string][]string{
	UploadPurposePrintFile: {"stl", "3mf", "step"},
	UploadPurposeEvidence:  {"png", "jpeg", "pdf"},
}

// KindOfContentType trả loại file theo Content-Type client khai (không phân hoa thường); rỗng = không hỗ trợ.
func KindOfContentType(contentType string) string {
	for kind, standard := range contentTypes {
		if strings.EqualFold(standard, contentType) {
			return kind
		}
	}
	return ""
}

// ContentTypeOf trả Content-Type chuẩn của loại kind (rỗng nếu không hỗ trợ).
func ContentTypeOf(kind string) string { return contentTypes[kind] }

// DetectKind nhận dạng loại file theo nội dung (magic bytes/cấu trúc), không tin tên file hay Content-Type client gửi.
// header là tối đa SignatureHeaderLength byte đầu, size là tổng dung lượng (STL nhị phân: 84 + 50 × số tam giác).
// Trả loại trong contentTypes hoặc rỗng nếu không nhận ra.
func DetectKind(header []byte, size int64) string {
	switch {
	case bytes.HasPrefix(header, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(header, []byte{0xFF, 0xD8, 0xFF}):
		return "jpeg"
	case len(header) >= 12 && bytes.HasPrefix(header, []byte("RIFF")) && string(header[8:12]) == "WEBP":
		return "webp"
	case bytes.HasPrefix(header, []byte("%PDF-")):
		return "pdf"
	case bytes.HasPrefix(header, []byte("PK\x03\x04")): // 3MF là gói OPC (zip)
		return "3mf"
	case bytes.HasPrefix(header, []byte("ISO-10303-21;")):
		return "step"
	// STL nhị phân kiểm trước: header 80 byte tự do, có file ghi "solid" ở đó.
	case len(header) >= 84 && size == 84+50*int64(binary.LittleEndian.Uint32(header[80:84])):
		return "stl"
	case bytes.HasPrefix(bytes.TrimLeft(header, " \t\r\n"), []byte("solid")):
		return "stl"
	}
	return ""
}

// FileUpload là một lần tải file in hoặc tệp căn cứ qua presigned PUT vào quarantine/ (spec §7.1, BRD §4.2), bảng
// file_upload: chỉ dùng được khi Status là UploadReady. Key lưu trữ suy ra từ id, không nhận từ client.
type FileUpload struct {
	id           string
	purpose      string
	fileName     string
	contentType  string
	kind         string
	declaredSize int64
	status       string
	rejectReason string
	sha256       string
	createdBy    string
	createdAt    time.Time
	updatedAt    time.Time
	version      int64
	events
}

// FileUploadPayload là payload audit của FileUploadCompleted/FileUploadAccepted/FileUploadRejected.
type FileUploadPayload struct {
	UploadID string `json:"uploadId"`
	Size     int64  `json:"size,omitempty"`
	Sha256   string `json:"sha256,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// NewFileUpload tạo upload id (UUIDv7 do app sinh) chờ client tải lên. fileName 1..UploadFileNameMaxLength ký tự, không
// chứa ký tự điều khiển, '/', '\'; contentType thuộc loại nhận của purpose; size 1..UploadMaxBytes. Content-Type lưu là dạng
// chuẩn của loại (client phải gửi đúng khi PUT). Lỗi: ErrUploadPurposeInvalid, ErrUploadFileNameInvalid,
// ErrUploadTypeNotAllowed, ErrUploadSizeInvalid.
func NewFileUpload(id, purpose, fileName, contentType string, size int64, createdBy string, now time.Time) (*FileUpload, error) {
	kinds, ok := purposeKinds[purpose]
	if !ok {
		return nil, ErrUploadPurposeInvalid
	}
	if strings.TrimSpace(fileName) == "" || utf8.RuneCountInString(fileName) > UploadFileNameMaxLength ||
		strings.ContainsFunc(fileName, func(character rune) bool {
			return unicode.IsControl(character) || character == '/' || character == '\\'
		}) {
		return nil, ErrUploadFileNameInvalid
	}
	kind := KindOfContentType(contentType)
	if !slices.Contains(kinds, kind) {
		return nil, ErrUploadTypeNotAllowed
	}
	if size <= 0 || size > UploadMaxBytes {
		return nil, ErrUploadSizeInvalid
	}
	return &FileUpload{id: id, purpose: purpose, fileName: fileName, contentType: contentTypes[kind], kind: kind, declaredSize: size,
		status: UploadPending, createdBy: createdBy, createdAt: now, updatedAt: now}, nil
}

// RestoreFileUpload dựng lại upload đã lưu; chỉ repository ở tầng store dùng, không kiểm lại bất biến.
func RestoreFileUpload(id, purpose, fileName, contentType, kind string, declaredSize int64, status, rejectReason, sha256, createdBy string,
	createdAt, updatedAt time.Time, version int64) *FileUpload {
	return &FileUpload{id: id, purpose: purpose, fileName: fileName, contentType: contentType, kind: kind, declaredSize: declaredSize, status: status,
		rejectReason: rejectReason, sha256: sha256, createdBy: createdBy, createdAt: createdAt, updatedAt: updatedAt, version: version}
}

// Complete ghi nhận client đã tải xong, chuyển sang UploadScanning và ghi nhận FileUploadCompleted. Đang kiểm thì không
// đổi gì (changed = false, gọi lặp an toàn). Đã có kết quả kiểm trả ErrUploadAlreadyInspected.
func (upload *FileUpload) Complete(now time.Time) (changed bool, err error) {
	switch upload.status {
	case UploadScanning:
		return false, nil
	case UploadPending:
	default:
		return false, ErrUploadAlreadyInspected
	}
	upload.status, upload.updatedAt = UploadScanning, now
	upload.record("FileUploadCompleted", FileUploadAggregateType, upload.id, FileUploadPayload{UploadID: upload.id})
	return true, nil
}

// RecordInspection ghi kết quả kiểm: rejectReason rỗng = đạt (lưu sha256, ghi nhận FileUploadAccepted với size thật), ngược
// lại từ chối (ghi nhận FileUploadRejected). Trả false và không đổi gì nếu upload không ở UploadScanning (kết quả đến muộn).
func (upload *FileUpload) RecordInspection(rejectReason string, size int64, sha256 string, now time.Time) bool {
	if upload.status != UploadScanning {
		return false
	}
	upload.updatedAt = now
	if rejectReason == "" {
		upload.status, upload.sha256 = UploadReady, sha256
		upload.record("FileUploadAccepted", FileUploadAggregateType, upload.id, FileUploadPayload{UploadID: upload.id, Size: size, Sha256: sha256})
		return true
	}
	upload.status, upload.rejectReason = UploadRejected, rejectReason
	upload.record("FileUploadRejected", FileUploadAggregateType, upload.id, FileUploadPayload{UploadID: upload.id, Reason: rejectReason})
	return true
}

// ReadyFor báo upload có mục đích purpose và đã đạt kiểm (dùng được).
func (upload *FileUpload) ReadyFor(purpose string) bool {
	return upload.purpose == purpose && upload.status == UploadReady && upload.sha256 != ""
}

// QuarantineKey trả key client tải lên (quarantine/{id}).
func (upload *FileUpload) QuarantineKey() string { return "quarantine/" + upload.id }

// ReadyKey trả key dùng được sau khi đạt (files/{id}); client không ghi được.
func (upload *FileUpload) ReadyKey() string { return "files/" + upload.id }

// ID trả định danh.
func (upload *FileUpload) ID() string { return upload.id }

// Purpose trả mục đích (UploadPurposePrintFile hoặc UploadPurposeEvidence).
func (upload *FileUpload) Purpose() string { return upload.purpose }

// FileName trả tên file gốc (chỉ để hiển thị/tải về, không dùng làm key).
func (upload *FileUpload) FileName() string { return upload.fileName }

// ContentType trả Content-Type chuẩn client phải gửi khi PUT.
func (upload *FileUpload) ContentType() string { return upload.contentType }

// Kind trả loại đã khai, đối chiếu với định dạng thật khi kiểm.
func (upload *FileUpload) Kind() string { return upload.kind }

// DeclaredSize trả dung lượng đã khai (byte).
func (upload *FileUpload) DeclaredSize() int64 { return upload.declaredSize }

// Status trả trạng thái.
func (upload *FileUpload) Status() string { return upload.status }

// RejectReason trả lý do từ chối (rỗng nếu không bị từ chối).
func (upload *FileUpload) RejectReason() string { return upload.rejectReason }

// Sha256 trả SHA-256 (hex thường) khi đã đạt, rỗng nếu chưa.
func (upload *FileUpload) Sha256() string { return upload.sha256 }

// CreatedBy trả id người xin upload.
func (upload *FileUpload) CreatedBy() string { return upload.createdBy }

// CreatedAt trả lúc tạo.
func (upload *FileUpload) CreatedAt() time.Time { return upload.createdAt }

// UpdatedAt trả lúc đổi trạng thái gần nhất.
func (upload *FileUpload) UpdatedAt() time.Time { return upload.updatedAt }

// Version trả phiên bản đã lưu (optimistic concurrency).
func (upload *FileUpload) Version() int64 { return upload.version }
