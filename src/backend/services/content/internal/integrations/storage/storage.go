// Package storage là adapter kho object S3 (SeaweedFS, spec §7.1) của content bằng minio-go (path-style): ký presigned PUT
// theo địa chỉ công khai. Kiểu của minio-go không ra khỏi gói.
package storage

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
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

// Storage cài app.UploadSigner. Dùng chung an toàn giữa goroutine.
type Storage struct {
	public *minio.Client
}

// New tạo client ký URL theo địa chỉ công khai (PublicURL, rỗng thì ServiceURL); không gọi mạng. Lỗi khi URL sai dạng.
func New(config Config) (*Storage, error) {
	address := config.PublicURL
	if address == "" {
		address = config.ServiceURL
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("storage: địa chỉ S3 %q không hợp lệ", address)
	}
	client, err := minio.New(parsed.Host, &minio.Options{Creds: credentials.NewStaticV4(config.AccessKey, config.SecretKey, ""),
		Secure: parsed.Scheme == "https", Region: region, BucketLookup: minio.BucketLookupPath})
	if err != nil {
		return nil, fmt.Errorf("storage: tạo client S3: %w", err)
	}
	return &Storage{public: client}, nil
}

// PresignPut ký PUT vào bucket/key hết hạn lúc expiresAt, header Content-Type bằng contentType nằm trong chữ ký.
func (storage *Storage) PresignPut(ctx context.Context, bucket, key, contentType string, expiresAt time.Time) (string, error) {
	signed, err := storage.public.PresignHeader(ctx, http.MethodPut, bucket, key, time.Until(expiresAt), nil, http.Header{"Content-Type": {contentType}})
	if err != nil {
		return "", fmt.Errorf("storage: ký presigned PUT: %w", err)
	}
	return signed.String(), nil
}
