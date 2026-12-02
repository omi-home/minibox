// Package storage là adapter kho object S3 (SeaweedFS, spec §7.1) của content bằng minio-go (path-style): ký presigned PUT
// theo địa chỉ công khai, kiểm/chuyển/ghi object qua địa chỉ nội bộ. Kiểu của minio-go không ra khỏi gói.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// region là region giả SeaweedFS chấp nhận; đặt sẵn để ký URL không phải gọi mạng hỏi vị trí bucket.
const region = "us-east-1"

// Config là cấu hình kho: ServiceURL là địa chỉ S3 nội bộ service gọi (vd. http://infra-seaweedfs:8333); PublicURL là địa chỉ
// trình duyệt dùng cho presigned URL (chữ ký gắn host), rỗng = ServiceURL; AccessKey/SecretKey chỉ có quyền trên bucket content-*.
type Config struct {
	ServiceURL string
	PublicURL  string
	AccessKey  string
	SecretKey  string
}

// Storage cài app.UploadSigner và app.ObjectStorage. Dùng chung an toàn giữa goroutine.
type Storage struct {
	internal *minio.Client
	public   *minio.Client
}

// New tạo client gọi nội bộ (ServiceURL) và client ký URL theo địa chỉ công khai (PublicURL, rỗng thì ServiceURL); không gọi
// mạng. Lỗi khi URL sai dạng.
func New(config Config) (*Storage, error) {
	internal, err := newClient(config.ServiceURL, config.AccessKey, config.SecretKey)
	if err != nil {
		return nil, err
	}
	public := internal
	if config.PublicURL != "" {
		if public, err = newClient(config.PublicURL, config.AccessKey, config.SecretKey); err != nil {
			return nil, err
		}
	}
	return &Storage{internal: internal, public: public}, nil
}

func newClient(address, accessKey, secretKey string) (*minio.Client, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("storage: địa chỉ S3 %q không hợp lệ", address)
	}
	client, err := minio.New(parsed.Host, &minio.Options{Creds: credentials.NewStaticV4(accessKey, secretKey, ""), Secure: parsed.Scheme == "https",
		Region: region, BucketLookup: minio.BucketLookupPath})
	if err != nil {
		return nil, fmt.Errorf("storage: tạo client S3: %w", err)
	}
	return client, nil
}

// PresignPut ký PUT vào bucket/key hết hạn lúc expiresAt, header Content-Type bằng contentType nằm trong chữ ký.
func (storage *Storage) PresignPut(ctx context.Context, bucket, key, contentType string, expiresAt time.Time) (string, error) {
	signed, err := storage.public.PresignHeader(ctx, http.MethodPut, bucket, key, time.Until(expiresAt), nil, http.Header{"Content-Type": {contentType}})
	if err != nil {
		return "", fmt.Errorf("storage: ký presigned PUT: %w", err)
	}
	return signed.String(), nil
}

// Size trả dung lượng object; found = false nếu không có.
func (storage *Storage) Size(ctx context.Context, bucket, key string) (int64, bool, error) {
	info, err := storage.internal.StatObject(ctx, bucket, key, minio.StatObjectOptions{})
	if notFound(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("storage: đọc dung lượng %s/%s: %w", bucket, key, err)
	}
	return info.Size, true, nil
}

// Open mở luồng đọc object; người gọi Close.
func (storage *Storage) Open(ctx context.Context, bucket, key string) (io.ReadCloser, error) {
	object, err := storage.internal.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("storage: mở %s/%s: %w", bucket, key, err)
	}
	return object, nil
}

// Move chép fromKey sang toKey trong cùng bucket rồi xoá bản gốc.
func (storage *Storage) Move(ctx context.Context, bucket, fromKey, toKey string) error {
	if _, err := storage.internal.CopyObject(ctx, minio.CopyDestOptions{Bucket: bucket, Object: toKey},
		minio.CopySrcOptions{Bucket: bucket, Object: fromKey}); err != nil {
		return fmt.Errorf("storage: chép %s/%s: %w", bucket, fromKey, err)
	}
	return storage.Delete(ctx, bucket, fromKey)
}

// Delete xoá object (không có thì thôi).
func (storage *Storage) Delete(ctx context.Context, bucket, key string) error {
	if err := storage.internal.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{}); err != nil && !notFound(err) {
		return fmt.Errorf("storage: xoá %s/%s: %w", bucket, key, err)
	}
	return nil
}

// Put ghi content vào bucket/key với Content-Type contentType; bản công khai đặt tên theo hash nội dung nên cache lâu dài được.
func (storage *Storage) Put(ctx context.Context, bucket, key, contentType string, content []byte) error {
	if _, err := storage.internal.PutObject(ctx, bucket, key, bytes.NewReader(content), int64(len(content)),
		minio.PutObjectOptions{ContentType: contentType, CacheControl: "public, max-age=31536000, immutable"}); err != nil {
		return fmt.Errorf("storage: ghi %s/%s: %w", bucket, key, err)
	}
	return nil
}

func notFound(err error) bool {
	if err == nil {
		return false
	}
	var response minio.ErrorResponse
	if errors.As(err, &response) {
		return response.StatusCode == http.StatusNotFound || strings.HasPrefix(response.Code, "NoSuch")
	}
	return false
}
