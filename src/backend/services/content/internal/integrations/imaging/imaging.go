// Package imaging là adapter xử lý ảnh công khai của content (spec §7.1, §7.3): Vips dùng libvips qua govips (chỉ có khi build
// với -tags vips và CGO, image Docker cài libvips), Fake cho test và dev không có libvips. Kiểu của govips không ra khỏi gói.
package imaging

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	_ "image/jpeg" // đăng ký bộ đọc header JPEG cho Fake
	_ "image/png"  // đăng ký bộ đọc header PNG cho Fake
	"slices"

	"minibox/services/content/internal/app"
	"minibox/services/content/internal/domain"
)

// formats là các định dạng mỗi chiều rộng được mã hoá lại, theo thứ tự trả về.
var formats = []struct{ format, extension, contentType string }{
	{"avif", "avif", "image/avif"},
	{"webp", "webp", "image/webp"},
	{"jpeg", "jpg", "image/jpeg"},
}

// targetWidths trả các chiều rộng cần sinh: mỗi chiều rộng trong widths giới hạn bởi chiều rộng gốc, bỏ trùng, tăng dần.
func targetWidths(widths []int, originalWidth int) []int {
	targets := make([]int, 0, len(widths))
	for _, width := range widths {
		targets = append(targets, min(width, originalWidth))
	}
	slices.Sort(targets)
	return slices.Compact(targets)
}

// Fake là bộ xử lý giả cho test và dev không có libvips: đọc kích thước từ header PNG/JPEG bằng thư viện chuẩn (WebP và ảnh
// hỏng coi là không giải mã được), sinh mỗi chiều rộng × định dạng một nội dung giả khác nhau theo ảnh gốc. Không mã hoá ảnh
// thật nên không dùng ở staging/production. Dùng chung an toàn.
type Fake struct{}

// Process cài app.MediaImageProcessor; không bao giờ trả lỗi.
func (Fake) Process(original []byte, widths []int) (app.ProcessedImage, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(original))
	if err != nil {
		return app.ProcessedImage{RejectReason: domain.RejectUndecodable}, nil
	}
	if int64(config.Width)*int64(config.Height) > app.MediaMaxPixels {
		return app.ProcessedImage{RejectReason: domain.RejectTooLarge}, nil
	}
	digest := sha256.Sum256(original)
	result := app.ProcessedImage{Width: config.Width, Height: config.Height}
	for _, width := range targetWidths(widths, config.Width) {
		height := max(1, config.Height*width/config.Width)
		for _, format := range formats {
			result.Renditions = append(result.Renditions, app.EncodedImage{Width: width, Height: height, Format: format.format,
				Extension: format.extension, ContentType: format.contentType,
				Content: fmt.Appendf(nil, "fake %s %dx%d %x", format.format, width, height, digest)})
		}
	}
	return result, nil
}
