package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"slices"
	"testing"

	"minibox/internal/pgtest"
	"minibox/services/content/internal/app"
	"minibox/services/content/internal/domain"
	"minibox/services/content/internal/integrations/storage"
)

// rawGet đọc object trần từ kho (SeaweedFS tạm không bật xác thực), trả status, Content-Type và nội dung.
func rawGet(t *testing.T, url string) (int, string, []byte) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, response.Header.Get("Content-Type"), content
}

// pngImage mã hoá ảnh width×height thành PNG.
func pngImage(t *testing.T, width, height int) []byte {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

// upload xin vé với contentType và dung lượng khai declaredSize, PUT content (nil = không PUT) rồi báo xong; trả id ảnh.
func (client apiClient) upload(s3 string, content []byte, contentType string, declaredSize int) string {
	client.t.Helper()
	status, ticket := client.send(http.MethodPost, "/admin/media", mediaManager, fmt.Sprintf("media-key-%x", sha256.Sum256(fmt.Appendf(slices.Clip(content), "|%s|%d", contentType, declaredSize))),
		fmt.Sprintf(`{"fileName":"anh","contentType":%q,"size":%d}`, contentType, declaredSize))
	if status != http.StatusOK {
		client.t.Fatalf("xin URL: %d %v", status, ticket)
	}
	id, _ := ticket["id"].(string)
	if content != nil {
		if status := rawStatus(client.t, http.MethodPut, ticket["url"].(string), ticket["contentType"].(string), content); status != http.StatusOK {
			client.t.Fatalf("PUT presigned: %d", status)
		}
	}
	if status, problem := client.send(http.MethodPost, "/admin/media/"+id+"/complete", mediaManager, "", ""); status != http.StatusNoContent {
		client.t.Fatalf("báo xong: %d %v", status, problem)
	}
	return id
}

// processAll chạy worker tới khi hết ảnh chờ xử lý (gọi thẳng ProcessNext như consumer.ProcessingWorker).
func (client apiClient) processAll() {
	client.t.Helper()
	for {
		id, err := client.media.ProcessNext(context.Background(), nil)
		if err != nil {
			client.t.Fatalf("xử lý %s: %v", id, err)
		}
		if id == "" {
			return
		}
	}
}

var publicPath = regexp.MustCompile(`^/media/([0-9a-f]{64})\.(avif|webp|jpg)$`)

// ac243_2: ảnh tải qua presigned PUT vào quarantine/, kiểm và xử lý nền thành các kích thước AVIF/WebP/JPEG ở
// public/<sha256 nội dung>; ảnh không đạt kiểm hoặc hỏng bị từ chối và xoá bản gốc.
func Test_ac243_2_xu_ly_nen_thanh_cac_ban_cong_khai(t *testing.T) {
	s3 := startSeaweed(t)
	objects, err := storage.New(storage.Config{ServiceURL: s3, AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	client := startContent(t, objects)
	bucket := s3 + "/" + app.MediaBucket + "/"

	photo := pngImage(t, 900, 600)
	ready := client.upload(s3, photo, "image/png", len(photo))
	broken := append([]byte("\x89PNG\r\n\x1a\n"), "broken"...)
	undecodable := client.upload(s3, broken, "image/png", len(broken))
	sizeMismatch := client.upload(s3, photo, "image/png", len(photo)+1)
	formatMismatch := client.upload(s3, photo, "image/jpeg", len(photo))
	eicar := append([]byte("\x89PNG\r\n\x1a\n"), "EICAR-STANDARD-ANTIVIRUS-TEST-FILE"...)
	infected := client.upload(s3, eicar, "image/png", len(eicar))
	missing := client.upload(s3, nil, "image/png", 10)
	client.processAll()

	status, view := client.send(http.MethodGet, "/admin/media/"+ready, mediaManager, "", "")
	if status != http.StatusOK || view["status"] != domain.MediaReady || view["width"] != 900.0 || view["height"] != 600.0 {
		t.Fatalf("ảnh đạt: %d %v", status, view)
	}
	renditions, _ := view["renditions"].([]any)
	var widths []int
	for _, item := range renditions {
		rendition := item.(map[string]any)
		widths = append(widths, int(rendition["width"].(float64)))
		match := publicPath.FindStringSubmatch(rendition["path"].(string))
		if match == nil {
			t.Fatalf("đường dẫn công khai sai dạng: %v", rendition)
		}
		status, contentType, content := rawGet(t, bucket+app.MediaPublicPrefix+match[1]+"."+match[2])
		digest := sha256.Sum256(content)
		if status != http.StatusOK || hex.EncodeToString(digest[:]) != match[1] || int64(len(content)) != int64(rendition["size"].(float64)) {
			t.Fatalf("bản %v trong kho: %d, tên phải là hash nội dung", rendition, status)
		}
		if want := map[string]string{"avif": "image/avif", "webp": "image/webp", "jpeg": "image/jpeg"}[rendition["format"].(string)]; contentType != want {
			t.Errorf("%v: Content-Type %q, muốn %q", rendition, contentType, want)
		}
	}
	if len(renditions) != 9 || !slices.Equal(slices.Compact(widths), []int{320, 640, 900}) {
		t.Fatalf("bản công khai: %v", renditions)
	}
	if status, _, _ := rawGet(t, bucket+"quarantine/"+ready); status != http.StatusNotFound {
		t.Fatalf("quarantine/ phải trống sau khi chuyển: %d", status)
	}
	if status, _, content := rawGet(t, bucket+"originals/"+ready); status != http.StatusOK || !bytes.Equal(content, photo) {
		t.Fatalf("bản gốc giữ ở originals/: %d", status)
	}

	for id, reason := range map[string]string{undecodable: domain.RejectUndecodable, sizeMismatch: domain.RejectSizeMismatch,
		formatMismatch: domain.RejectFormatMismatch, infected: domain.RejectInfected, missing: domain.RejectMissing} {
		status, view := client.send(http.MethodGet, "/admin/media/"+id, mediaManager, "", "")
		if status != http.StatusOK || view["status"] != domain.MediaRejected || view["rejectReason"] != reason || len(view["renditions"].([]any)) != 0 {
			t.Errorf("muốn từ chối %s: %d %v", reason, status, view)
		}
		for _, prefix := range []string{"quarantine/", "originals/"} {
			if status, _, _ := rawGet(t, bucket+prefix+id); status != http.StatusNotFound {
				t.Errorf("%s: %s%s phải bị xoá, có %d", reason, prefix, id, status)
			}
		}
	}
	audit := pgtest.Scalar[string](t, client.migrator, `SELECT string_agg(action || ':' || actor || ':' || coalesce(payload->>'reason', payload->>'renditions'), ',' ORDER BY action, payload->>'reason')
		FROM audit_log WHERE action <> 'MediaUploadCompleted'`)
	if want := "MediaImageReady:system:9,MediaImageRejected:system:format_mismatch,MediaImageRejected:system:infected," +
		"MediaImageRejected:system:missing,MediaImageRejected:system:size_mismatch,MediaImageRejected:system:undecodable"; audit != want {
		t.Fatalf("audit = %q", audit)
	}
	// Ảnh đã có kết quả không bị nhặt lại.
	if id, err := client.media.ProcessNext(context.Background(), nil); id != "" || err != nil {
		t.Fatalf("còn ảnh chờ xử lý: %q %v", id, err)
	}
}
