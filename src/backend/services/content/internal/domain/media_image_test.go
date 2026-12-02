package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)

func TestNewMediaImageKiemDauVao(t *testing.T) {
	type testCase struct {
		name, fileName, contentType string
		size                        int64
		want                        error
	}
	for _, testCase := range []testCase{
		{"pdf không nhận", "a.pdf", "application/pdf", 10, ErrMediaTypeNotAllowed},
		{"svg không nhận", "a.svg", "image/svg+xml", 10, ErrMediaTypeNotAllowed},
		{"quá 20 MiB", "a.png", "image/png", MediaMaxBytes + 1, ErrMediaSizeInvalid},
		{"dung lượng 0", "a.png", "image/png", 0, ErrMediaSizeInvalid},
		{"tên chứa /", "../a.png", "image/png", 10, ErrMediaFileNameInvalid},
		{"tên toàn khoảng trắng", "  ", "image/png", 10, ErrMediaFileNameInvalid},
		{"tên quá dài", strings.Repeat("ả", MediaFileNameMaxLength+1), "image/png", 10, ErrMediaFileNameInvalid},
		{"Content-Type hoa thường lẫn", "a.webp", "Image/WebP", 10, nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NewMediaImage("id-1", testCase.fileName, testCase.contentType, testCase.size, "staff-1", now)
			if !errors.Is(err, testCase.want) {
				t.Fatalf("muốn %v, có %v", testCase.want, err)
			}
		})
	}
}

func TestMediaImageKeyVaContentTypeChuan(t *testing.T) {
	image, err := NewMediaImage("id-1", "den.jpg", "IMAGE/JPEG", 1000, "staff-1", now)
	if err != nil {
		t.Fatal(err)
	}
	if image.QuarantineKey() != "quarantine/id-1" || image.ContentType() != "image/jpeg" || image.Kind() != "jpeg" || image.Status() != MediaPending {
		t.Fatalf("key %q, content type %q, kind %q, status %q", image.QuarantineKey(), image.ContentType(), image.Kind(), image.Status())
	}
}

func TestMediaImageBaoXongMotLan(t *testing.T) {
	image, _ := NewMediaImage("id-1", "den.jpg", "image/jpeg", 1000, "staff-1", now)
	later := now.Add(time.Minute)
	if changed, err := image.Complete(later); err != nil || !changed {
		t.Fatalf("lần đầu: changed %v, err %v", changed, err)
	}
	if changed, err := image.Complete(later); err != nil || changed {
		t.Fatalf("gọi lặp khi đang xử lý: changed %v, err %v", changed, err)
	}
	events := image.PullEvents()
	if len(events) != 1 || events[0].Action != "MediaUploadCompleted" || image.Status() != MediaProcessing || !image.UpdatedAt().Equal(later) {
		t.Fatalf("events %v, status %q", events, image.Status())
	}
	for _, status := range []string{MediaReady, MediaRejected} {
		done := RestoreMediaImage("id-2", "a.png", "png", 10, status, "staff-1", now, now, 3)
		if _, err := done.Complete(later); !errors.Is(err, ErrMediaAlreadyProcessed) {
			t.Fatalf("%s: muốn ErrMediaAlreadyProcessed, có %v", status, err)
		}
	}
}
