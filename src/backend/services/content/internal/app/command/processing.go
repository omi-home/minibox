package command

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"minibox/pkg/audit"
	"minibox/services/content/internal/app"
	"minibox/services/content/internal/domain"
)

// ProcessNext kiểm và xử lý ảnh đang chờ xử lý cũ nhất có id ngoài skip (job nền, audit ghi actor system): chuyển ra khỏi
// quarantine, kiểm dung lượng, định dạng thật, quét mã độc, mã hoá lại thành các bản công khai ở public/{sha256}.{đuôi} rồi
// ghi ready/rejected trong cùng transaction đang khoá dòng ảnh (worker khác bỏ qua). Trả id đã nhặt (rỗng = không còn ảnh
// chờ) để người gọi hoãn thử lại ảnh đó khi lỗi. Lỗi kho/bộ quét/xử lý ảnh/DB là lỗi hạ tầng: transaction rollback, ảnh vẫn
// chờ xử lý; lần thử lại ghi đè cùng key là vô hại (tên theo hash nội dung).
// ponytail: giữ transaction + FOR UPDATE suốt lúc quét và mã hoá (cùng finding 595.64 của catalog); tách lease khi nhiều worker.
func (handler *Media) ProcessNext(ctx context.Context, skip []string) (string, error) {
	var id string
	err := handler.unitOfWork.Do(audit.AsSystem(ctx), func(ctx context.Context) error {
		image, err := handler.images.NextProcessing(ctx, skip)
		if err != nil || image == nil {
			return err
		}
		id = image.ID()
		if err := handler.process(ctx, image); err != nil {
			return err
		}
		if err := handler.images.Update(ctx, image); err != nil {
			return err
		}
		return writeEvents(ctx, image.PullEvents())
	})
	return id, err
}

// process kiểm rồi xử lý một ảnh, ghi kết quả vào aggregate (MarkReady hoặc Reject). Bản gốc đạt kiểm giữ ở OriginalKey;
// không đạt thì bị xoá.
func (handler *Media) process(ctx context.Context, image *domain.MediaImage) error {
	original, reason, err := handler.inspect(ctx, image)
	if err != nil {
		return err
	}
	if reason != "" {
		return image.Reject(reason, handler.now())
	}
	processed, err := handler.processor.Process(original, app.MediaWidths)
	if err != nil {
		return fmt.Errorf("command: xử lý ảnh: %w", err)
	}
	if processed.RejectReason != "" {
		if err := handler.storage.Delete(ctx, app.MediaBucket, image.OriginalKey()); err != nil {
			return err
		}
		return image.Reject(processed.RejectReason, handler.now())
	}
	renditions := make([]domain.Rendition, 0, len(processed.Renditions))
	for _, encoded := range processed.Renditions {
		digest := sha256.Sum256(encoded.Content)
		key := app.MediaPublicPrefix + hex.EncodeToString(digest[:]) + "." + encoded.Extension
		if err := handler.storage.Put(ctx, app.MediaBucket, key, encoded.ContentType, encoded.Content); err != nil {
			return err
		}
		renditions = append(renditions, domain.Rendition{Width: encoded.Width, Height: encoded.Height, Format: encoded.Format, Key: key,
			Size: int64(len(encoded.Content))})
	}
	digest := sha256.Sum256(original)
	return image.MarkReady(hex.EncodeToString(digest[:]), processed.Width, processed.Height, renditions, handler.now())
}

// inspect chuyển ảnh ra khỏi quarantine rồi kiểm: đạt trả nội dung bản gốc (đã ở OriginalKey), không đạt trả lý do (bản gốc
// đã bị xoá). Idempotent: lần thử lại sau khi đã chuyển thì kiểm bản ở OriginalKey.
func (handler *Media) inspect(ctx context.Context, image *domain.MediaImage) (original []byte, reason string, err error) {
	bucket, key := app.MediaBucket, image.OriginalKey()
	// Chuyển ra khỏi quarantine/ trước khi kiểm (finding 595.74): presigned PUT còn hạn thì client vẫn ghi đè được quarantine/;
	// kiểm ở đó rồi mới chuyển thì bản bị đè giữa chừng lọt qua (TOCTOU). Client không ghi được originals/, nên dung lượng,
	// định dạng, quét mã độc, sha256 và xử lý ảnh đều trên cùng một bản, không tin dung lượng khai.
	if _, found, err := handler.storage.Size(ctx, bucket, image.QuarantineKey()); err != nil {
		return nil, "", err
	} else if found {
		if err := handler.storage.Move(ctx, bucket, image.QuarantineKey(), key); err != nil {
			return nil, "", err
		}
	}
	size, found, err := handler.storage.Size(ctx, bucket, key)
	if err != nil {
		return nil, "", err
	}
	if !found {
		return nil, domain.RejectMissing, nil
	}
	if size != image.DeclaredSize() {
		return handler.reject(ctx, key, domain.RejectSizeMismatch)
	}
	content, err := handler.storage.Open(ctx, bucket, key)
	if err != nil {
		return nil, "", err
	}
	defer content.Close()
	// Đọc tối đa size + 1 byte: object bị thay sau khi đo (không thể với originals/, nhưng không tin kho) thì vẫn chặn được bộ nhớ.
	original, err = io.ReadAll(io.LimitReader(content, size+1))
	if err != nil {
		return nil, "", fmt.Errorf("command: đọc ảnh gốc: %w", err)
	}
	if int64(len(original)) != size {
		return handler.reject(ctx, key, domain.RejectSizeMismatch)
	}
	if domain.DetectKind(original[:min(len(original), domain.SignatureHeaderLength)]) != image.Kind() {
		return handler.reject(ctx, key, domain.RejectFormatMismatch)
	}
	clean, _, err := handler.scanner.Scan(ctx, bytes.NewReader(original))
	if err != nil {
		return nil, "", fmt.Errorf("command: quét mã độc: %w", err)
	}
	if !clean {
		return handler.reject(ctx, key, domain.RejectInfected)
	}
	return original, "", nil
}

func (handler *Media) reject(ctx context.Context, key, reason string) ([]byte, string, error) {
	if err := handler.storage.Delete(ctx, app.MediaBucket, key); err != nil {
		return nil, "", err
	}
	return nil, reason, nil
}
