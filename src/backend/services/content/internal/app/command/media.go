// Package command chứa các lệnh đổi trạng thái của service content: input + handler.
// Handler: authz.Ensure (quyền content không có phạm vi dữ liệu nên kiểm trước khi khoá/tải) → UnitOfWork.Do(tải/tạo
// aggregate → method domain → lưu + audit từng event).
package command

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"minibox/pkg/audit"
	"minibox/pkg/authz"
	"minibox/pkg/currentuser"
	"minibox/services/content/internal/app"
	"minibox/services/content/internal/domain"
)

// UploadURLLifetime là thời hạn presigned PUT.
const UploadURLLifetime = 15 * time.Minute

// RequestMediaUploadInput là yêu cầu presigned PUT cho ảnh công khai.
type RequestMediaUploadInput struct {
	FileName    string
	ContentType string
	Size        int64
}

// MediaUploadTicket là vé tải lên: client PUT nội dung tới URL với header Content-Type bằng ContentType trước ExpiresAt, rồi báo xong.
type MediaUploadTicket struct {
	ID          string
	URL         string
	ContentType string
	ExpiresAt   time.Time
}

// Media là handler lệnh ảnh công khai (spec §7.1): xin presigned PUT → client PUT vào quarantine/ → báo xong → kiểm + xử lý nền.
type Media struct {
	unitOfWork app.UnitOfWork
	images     app.MediaImageRepository
	signer     app.UploadSigner
	storage    app.ObjectStorage
	scanner    app.MalwareScanner
	processor  app.MediaImageProcessor
	now        app.Clock
}

// MediaPorts là các port Media cần.
type MediaPorts struct {
	UnitOfWork app.UnitOfWork
	Images     app.MediaImageRepository
	Signer     app.UploadSigner
	Storage    app.ObjectStorage
	Scanner    app.MalwareScanner
	Processor  app.MediaImageProcessor
	Now        app.Clock
}

// NewMedia ghép handler từ các port (gọi ở cmd/content).
func NewMedia(ports MediaPorts) *Media {
	return &Media{unitOfWork: ports.UnitOfWork, images: ports.Images, signer: ports.Signer, storage: ports.Storage, scanner: ports.Scanner,
		processor: ports.Processor, now: ports.Now}
}

// RequestUpload tạo ảnh chờ tải và ký presigned PUT vào quarantine/ của app.MediaBucket; gửi lặp cùng Idempotency-Key trả lại
// vé lần đầu (middleware). Lỗi: authz.ErrForbidden; lỗi của domain.NewMediaImage; lỗi ký URL (hạ tầng).
func (handler *Media) RequestUpload(ctx context.Context, input RequestMediaUploadInput) (MediaUploadTicket, error) {
	if err := authz.Ensure(ctx, app.PermissionMediaManage, ""); err != nil {
		return MediaUploadTicket{}, err
	}
	user, _ := currentuser.From(ctx)
	now := handler.now()
	var ticket MediaUploadTicket
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		image, err := domain.NewMediaImage(newID(), input.FileName, input.ContentType, input.Size, user.ID, now)
		if err != nil {
			return err
		}
		if err := handler.images.Add(ctx, image); err != nil {
			return err
		}
		expiresAt := now.Add(UploadURLLifetime)
		url, err := handler.signer.PresignPut(ctx, app.MediaBucket, image.QuarantineKey(), image.ContentType(), expiresAt)
		if err != nil {
			return fmt.Errorf("command: ký presigned PUT: %w", err)
		}
		ticket = MediaUploadTicket{ID: image.ID(), URL: url, ContentType: image.ContentType(), ExpiresAt: expiresAt}
		return nil
	})
	return ticket, err
}

// CompleteUpload báo client đã PUT xong: ảnh chuyển sang processing (bước nền kiểm + xử lý nhặt). Gọi lặp an toàn khi đang
// xử lý. Lỗi: authz.ErrForbidden; domain.ErrMediaNotFound; domain.ErrMediaAlreadyProcessed.
func (handler *Media) CompleteUpload(ctx context.Context, id string) error {
	if err := authz.Ensure(ctx, app.PermissionMediaManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		image, err := handler.images.GetForUpdate(ctx, id)
		if err != nil {
			return err
		}
		changed, err := image.Complete(handler.now())
		if err != nil || !changed {
			return err
		}
		if err := handler.images.Update(ctx, image); err != nil {
			return err
		}
		return writeEvents(ctx, image.PullEvents())
	})
}

// newID sinh UUIDv7 cho bản ghi mới. ponytail: uuid.NewV7 chỉ lỗi khi nguồn ngẫu nhiên của hệ điều hành hỏng; khi đó dừng hẳn.
func newID() string {
	id, err := uuid.NewV7()
	if err != nil {
		panic(fmt.Errorf("command: sinh UUIDv7: %w", err))
	}
	return id.String()
}

// writeEvents ghi mỗi event của aggregate một dòng audit_log trong transaction đang mở ở ctx.
func writeEvents(ctx context.Context, events []domain.Event) error {
	for _, event := range events {
		if err := audit.Write(ctx, audit.Entry{Action: event.Action, AggregateType: event.AggregateType, AggregateID: event.AggregateID,
			Payload: event.Payload}); err != nil {
			return err
		}
	}
	return nil
}
