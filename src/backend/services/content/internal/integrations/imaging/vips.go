//go:build vips

package imaging

import (
	"fmt"
	"log/slog"
	"sync"

	"github.com/davidbyttow/govips/v2/vips"

	"minibox/services/content/internal/app"
	"minibox/services/content/internal/domain"
)

// unbounded là chiều cao "không giới hạn" (VIPS_MAX_COORD) để thumbnail chỉ khống chế chiều rộng.
const unbounded = 10_000_000

// startup khởi động libvips rồi mã hoá thử một ảnh nhỏ sang mọi định dạng: thiếu encoder (vd. libheif-aom cho AVIF) thì báo lỗi
// lúc khởi động, thay vì Process coi mọi ảnh là không giải mã được.
var startup = sync.OnceValue(func() error {
	vips.LoggingSettings(func(domainName string, level vips.LogLevel, message string) {
		slog.Warn("libvips", "domain", domainName, "level", int(level), "message", message)
	}, vips.LogLevelWarning)
	if err := vips.Startup(&vips.Config{ConcurrencyLevel: 1}); err != nil {
		return err
	}
	sample, err := vips.Black(8, 8)
	if err != nil {
		return err
	}
	defer sample.Close()
	png, _, err := sample.ExportPng(vips.NewPngExportParams())
	if err != nil {
		return err
	}
	for _, format := range formats {
		if _, err := encode(png, 8, format.format); err != nil {
			return fmt.Errorf("mã hoá thử %s: %w", format.format, err)
		}
	}
	return nil
})

// Vips xử lý ảnh bằng libvips: thumbnail xoay theo EXIF và đưa về sRGB, rồi mã hoá lại AVIF/WebP/JPEG với keep=none (không giữ
// EXIF/GPS, XMP, IPTC, ICC). Dùng chung an toàn giữa goroutine.
type Vips struct{}

// NewVips khởi động libvips một lần cho cả tiến trình; lỗi khi thư viện không nạp được.
func NewVips() (app.MediaImageProcessor, error) {
	if err := startup(); err != nil {
		return nil, fmt.Errorf("imaging: khởi động libvips: %w", err)
	}
	return Vips{}, nil
}

// Process cài app.MediaImageProcessor. libvips báo lỗi giải mã/mã hoá → domain.RejectUndecodable (như bản .NET), không trả lỗi.
func (Vips) Process(original []byte, widths []int) (app.ProcessedImage, error) {
	width, height, reason := probe(original)
	if reason != "" {
		return app.ProcessedImage{RejectReason: reason}, nil
	}
	result := app.ProcessedImage{Width: width, Height: height}
	for _, target := range targetWidths(widths, width) {
		for _, format := range formats {
			encoded, err := encode(original, target, format.format)
			if err != nil {
				return app.ProcessedImage{RejectReason: domain.RejectUndecodable}, nil
			}
			encoded.Extension, encoded.ContentType = format.extension, format.contentType
			result.Renditions = append(result.Renditions, encoded)
		}
	}
	return result, nil
}

// probe chỉ đọc header (libvips nạp lười) để kiểm số điểm ảnh trước khi giải mã toàn bộ (chặn decompression bomb), trả kích
// thước sau khi xoay theo EXIF.
func probe(original []byte) (width, height int, reason string) {
	header, err := vips.LoadImageFromBuffer(original, vips.NewImportParams())
	if err != nil {
		return 0, 0, domain.RejectUndecodable
	}
	defer header.Close()
	if int64(header.Width())*int64(header.Height()) > app.MediaMaxPixels {
		return 0, 0, domain.RejectTooLarge
	}
	width, height = header.Width(), header.Height()
	if orientation := header.Orientation(); orientation >= 5 && orientation <= 8 { // xoay 90°/270°
		width, height = height, width
	}
	return width, height, ""
}

// encode thu nhỏ original về chiều rộng target rồi mã hoá format (avif, webp, jpeg; JPEG không có kênh alpha nên nền trắng).
// ponytail: mỗi định dạng giải mã lại từ buffer (thumbnail đọc tuần tự, không mã hoá lặp an toàn trên cùng một ảnh), tốn CPU
// gấp ba; giữ ảnh đã thu nhỏ trong bộ nhớ (copy_memory) nếu govips mở API đó.
func encode(original []byte, target int, format string) (app.EncodedImage, error) {
	thumbnail, err := vips.LoadThumbnailFromBuffer(original, target, unbounded, vips.InterestingNone, vips.SizeDown, vips.NewImportParams())
	if err != nil {
		return app.EncodedImage{}, err
	}
	defer thumbnail.Close()
	var content []byte
	switch format {
	case "avif":
		content, _, err = thumbnail.ExportAvif(&vips.AvifExportParams{Quality: 55, Effort: 2, Keep: vips.ForeignKeepNone})
	case "webp":
		content, _, err = thumbnail.ExportWebp(&vips.WebpExportParams{Quality: 80, Keep: vips.ForeignKeepNone})
	default:
		if thumbnail.HasAlpha() {
			if err := thumbnail.Flatten(&vips.Color{R: 255, G: 255, B: 255}); err != nil {
				return app.EncodedImage{}, err
			}
		}
		content, _, err = thumbnail.ExportJpeg(&vips.JpegExportParams{Quality: 82, Interlace: true, OptimizeCoding: true, Keep: vips.ForeignKeepNone})
	}
	if err != nil {
		return app.EncodedImage{}, err
	}
	return app.EncodedImage{Width: thumbnail.Width(), Height: thumbnail.Height(), Format: format, Content: content}, nil
}
