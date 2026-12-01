package command

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"time"

	"minibox/pkg/audit"
	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// UploadURLLifetime là thời hạn presigned PUT.
const UploadURLLifetime = 15 * time.Minute

// Bucket S3 của catalog (spec §7.1); credential của catalog chỉ có quyền trên các bucket catalog-*.
const (
	// BucketFiles chứa file in, riêng tư, chỉ truy cập qua presigned URL.
	BucketFiles = "catalog-files"
	// BucketEvidence chứa tệp căn cứ (tuyên bố an toàn, nguồn quyền), riêng tư.
	BucketEvidence = "catalog-evidence"
)

// UploadBucket trả bucket theo mục đích upload.
func UploadBucket(purpose string) string {
	if purpose == domain.UploadPurposeEvidence {
		return BucketEvidence
	}
	return BucketFiles
}

// RequestUploadInput là yêu cầu presigned PUT; Purpose rỗng = domain.UploadPurposePrintFile.
type RequestUploadInput struct {
	FileName    string
	ContentType string
	Size        int64
	Purpose     string
}

// UploadTicket là vé tải lên: client PUT nội dung tới URL với header Content-Type bằng ContentType trước ExpiresAt, rồi báo xong.
type UploadTicket struct {
	ID          string
	URL         string
	ContentType string
	ExpiresAt   time.Time
}

// Uploads là handler lệnh upload qua quarantine (spec §7.1): xin presigned PUT → client PUT vào quarantine/ → báo xong →
// kiểm nền (InspectNext) → ready | rejected.
type Uploads struct {
	unitOfWork app.UnitOfWork
	uploads    app.UploadRepository
	signer     app.UploadSigner
	storage    app.QuarantineStorage
	scanner    app.MalwareScanner
	now        app.Clock
}

// UploadPorts là các port Uploads cần.
type UploadPorts struct {
	UnitOfWork app.UnitOfWork
	Uploads    app.UploadRepository
	Signer     app.UploadSigner
	Storage    app.QuarantineStorage
	Scanner    app.MalwareScanner
	Now        app.Clock
}

// NewUploads ghép handler từ các port (gọi ở cmd/catalog).
func NewUploads(ports UploadPorts) *Uploads {
	return &Uploads{unitOfWork: ports.UnitOfWork, uploads: ports.Uploads, signer: ports.Signer, storage: ports.Storage, scanner: ports.Scanner, now: ports.Now}
}

// Request tạo upload chờ tải và ký presigned PUT vào quarantine/ của bucket theo mục đích; gửi lặp cùng Idempotency-Key trả
// lại vé lần đầu (middleware). Lỗi: authz.ErrForbidden; lỗi của domain.NewFileUpload; lỗi ký URL (hạ tầng).
func (handler *Uploads) Request(ctx context.Context, input RequestUploadInput) (UploadTicket, error) {
	if err := authz.Ensure(ctx, app.PermissionFileManage, ""); err != nil {
		return UploadTicket{}, err
	}
	if input.Purpose == "" {
		input.Purpose = domain.UploadPurposePrintFile
	}
	now := handler.now()
	var ticket UploadTicket
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		upload, err := domain.NewFileUpload(newID(), input.Purpose, input.FileName, input.ContentType, input.Size, actor(ctx), now)
		if err != nil {
			return err
		}
		if err := handler.uploads.Add(ctx, upload); err != nil {
			return err
		}
		expiresAt := now.Add(UploadURLLifetime)
		url, err := handler.signer.PresignPut(ctx, UploadBucket(upload.Purpose()), upload.QuarantineKey(), upload.ContentType(), expiresAt)
		if err != nil {
			return fmt.Errorf("command: ký presigned PUT: %w", err)
		}
		ticket = UploadTicket{ID: upload.ID(), URL: url, ContentType: upload.ContentType(), ExpiresAt: expiresAt}
		return nil
	})
	return ticket, err
}

// Complete báo client đã PUT xong: upload chuyển sang kiểm (bước nền InspectNext nhặt). Gọi lặp an toàn khi đang kiểm.
// Lỗi: authz.ErrForbidden; domain.ErrUploadNotFound; domain.ErrUploadAlreadyInspected.
func (handler *Uploads) Complete(ctx context.Context, id string) error {
	if err := authz.Ensure(ctx, app.PermissionFileManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		upload, err := handler.uploads.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		changed, err := upload.Complete(handler.now())
		if err != nil || !changed {
			return err
		}
		if err := handler.uploads.Update(ctx, upload); err != nil {
			return err
		}
		return writeEvents(ctx, upload.PullEvents())
	})
}

// InspectNext kiểm upload đang chờ kiểm cũ nhất có id ngoài skip (job nền, audit ghi actor system): chuyển ra khỏi quarantine,
// kiểm dung lượng, định dạng thật, quét mã độc rồi ghi ready/rejected trong cùng transaction đang khoá dòng upload (worker khác
// bỏ qua). Trả id đã nhặt (rỗng = không còn upload chờ) để người gọi hoãn thử lại upload đó khi lỗi. Lỗi kho/bộ quét/DB là lỗi
// hạ tầng: transaction rollback, upload vẫn chờ kiểm.
func (handler *Uploads) InspectNext(ctx context.Context, skip []string) (string, error) {
	var id string
	err := handler.unitOfWork.Do(audit.AsSystem(ctx), func(ctx context.Context) error {
		upload, err := handler.uploads.NextScanning(ctx, skip)
		if err != nil || upload == nil {
			return err
		}
		id = upload.ID()
		reason, size, sha256, err := handler.inspect(ctx, upload)
		if err != nil {
			return err
		}
		upload.RecordInspection(reason, size, sha256, handler.now())
		if err := handler.uploads.Update(ctx, upload); err != nil {
			return err
		}
		return writeEvents(ctx, upload.PullEvents())
	})
	return id, err
}

// inspect kiểm một upload trong quarantine: đạt trả reason rỗng kèm dung lượng + SHA-256 (file đã ở ReadyKey), không đạt trả
// lý do (file đã bị xoá). Idempotent: lần thử lại sau khi đã chuyển thì kiểm bản ở ReadyKey.
func (handler *Uploads) inspect(ctx context.Context, upload *domain.FileUpload) (reason string, size int64, digest string, err error) {
	bucket, key := UploadBucket(upload.Purpose()), upload.ReadyKey()
	// Chuyển ra khỏi quarantine/ trước khi kiểm: presigned PUT còn hạn thì client vẫn ghi đè được quarantine/; kiểm ở đó rồi mới
	// chuyển thì bản bị đè giữa chừng lọt vào key dùng được (TOCTOU). Key dùng được client không ghi được, nên mọi bước kiểm
	// đều trên cùng một bản.
	if _, found, err := handler.storage.Size(ctx, bucket, upload.QuarantineKey()); err != nil {
		return "", 0, "", err
	} else if found {
		if err := handler.storage.Move(ctx, bucket, upload.QuarantineKey(), key); err != nil {
			return "", 0, "", err
		}
	}
	size, found, err := handler.storage.Size(ctx, bucket, key)
	if err != nil {
		return "", 0, "", err
	}
	if !found {
		return domain.RejectMissing, 0, "", nil
	}
	if size != upload.DeclaredSize() {
		return handler.reject(ctx, bucket, key, domain.RejectSizeMismatch)
	}
	header, err := handler.readHeader(ctx, bucket, key, size)
	if err != nil {
		return "", 0, "", err
	}
	if domain.DetectKind(header, size) != upload.Kind() {
		return handler.reject(ctx, bucket, key, domain.RejectFormatMismatch)
	}
	content, err := handler.storage.Open(ctx, bucket, key)
	if err != nil {
		return "", 0, "", err
	}
	defer content.Close()
	hash := sha256.New()
	clean, _, err := handler.scanner.Scan(ctx, io.TeeReader(content, hash))
	if err != nil {
		return "", 0, "", fmt.Errorf("command: quét mã độc: %w", err)
	}
	if !clean {
		return handler.reject(ctx, bucket, key, domain.RejectInfected)
	}
	return "", size, hex.EncodeToString(hash.Sum(nil)), nil
}

func (handler *Uploads) readHeader(ctx context.Context, bucket, key string, size int64) ([]byte, error) {
	content, err := handler.storage.Open(ctx, bucket, key)
	if err != nil {
		return nil, err
	}
	defer content.Close()
	header := make([]byte, min(int64(domain.SignatureHeaderLength), size))
	if _, err := io.ReadFull(content, header); err != nil {
		return nil, fmt.Errorf("command: đọc đầu file: %w", err)
	}
	return header, nil
}

func (handler *Uploads) reject(ctx context.Context, bucket, key, reason string) (string, int64, string, error) {
	if err := handler.storage.Delete(ctx, bucket, key); err != nil {
		return "", 0, "", err
	}
	return reason, 0, "", nil
}
