//go:build vips

// Test xử lý ảnh thật bằng libvips; chạy trong image Docker của content (go.Dockerfile LIBVIPS=1), không chạy ở go test thường.
package imaging

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"slices"
	"strings"
	"testing"

	"github.com/davidbyttow/govips/v2/vips"

	"minibox/services/content/internal/app"
	"minibox/services/content/internal/domain"
)

// gpsExif dựng EXIF tối thiểu (little-endian): IFD0 chỉ có con trỏ GPS IFD; GPS IFD có GPSLatitudeRef = N, GPSLatitude = 10° 30' 0".
func gpsExif() []byte {
	tiff := make([]byte, 80)
	order := binary.LittleEndian
	copy(tiff, "II")
	order.PutUint16(tiff[2:], 42)
	order.PutUint32(tiff[4:], 8)
	entry := func(offset int, tag, kind uint16, count, value uint32) {
		order.PutUint16(tiff[offset:], tag)
		order.PutUint16(tiff[offset+2:], kind)
		order.PutUint32(tiff[offset+4:], count)
		order.PutUint32(tiff[offset+8:], value)
	}
	order.PutUint16(tiff[8:], 1)         // IFD0: 1 mục
	entry(10, 0x8825, 4, 1, 26)          // GPSInfo → offset 26
	order.PutUint16(tiff[26:], 2)        // GPS IFD: 2 mục
	entry(28, 0x0001, 2, 2, uint32('N')) // GPSLatitudeRef "N\0"
	entry(40, 0x0002, 5, 3, 56)          // GPSLatitude → offset 56
	for i, degree := range []uint32{10, 30, 0} {
		order.PutUint32(tiff[56+i*8:], degree)
		order.PutUint32(tiff[60+i*8:], 1)
	}
	return append([]byte("Exif\x00\x00"), tiff...)
}

// segment trả một segment JPEG marker (APPn) chứa payload.
func segment(marker byte, payload []byte) []byte {
	header := []byte{0xFF, marker, 0, 0}
	binary.BigEndian.PutUint16(header[2:], uint16(len(payload)+2))
	return append(header, payload...)
}

// photoWithGps mã hoá ảnh chuyển màu width×height thành JPEG rồi chèn APP1 EXIF (có GPS) và APP1 XMP ngay sau SOI.
func photoWithGps(t *testing.T, width, height int) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			picture.Set(x, y, color.RGBA{R: uint8(255 * x / width), G: uint8(255 * y / height), B: 128, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, picture, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	plain := encoded.Bytes()
	xmp := append([]byte("http://ns.adobe.com/xap/1.0/\x00"), "<x:xmpmeta xmlns:x='adobe:ns:meta/'><gps>10.5</gps></x:xmpmeta>"...)
	return slices.Concat(plain[:2], segment(0xE1, gpsExif()), segment(0xE1, xmp), plain[2:])
}

func metadataFields(t *testing.T, content []byte) []string {
	t.Helper()
	decoded, err := vips.NewImageFromBuffer(content)
	if err != nil {
		t.Fatal(err)
	}
	defer decoded.Close()
	return slices.DeleteFunc(decoded.GetFields(), func(field string) bool {
		return !strings.HasPrefix(field, "exif") && !strings.HasPrefix(field, "xmp") && !strings.HasPrefix(field, "iptc")
	})
}

func newProcessor(t *testing.T) app.MediaImageProcessor {
	t.Helper()
	processor, err := NewVips()
	if err != nil {
		t.Fatal(err)
	}
	return processor
}

func Test_ac243_1_anh_co_exif_gps_sau_xu_ly_khong_con_metadata(t *testing.T) {
	input := photoWithGps(t, 800, 600)
	if fields := metadataFields(t, input); !slices.Contains(fields, "exif-ifd3-GPSLatitude") {
		t.Fatalf("ảnh đầu vào phải có GPS để test có nghĩa: %v", fields)
	}
	result, err := newProcessor(t).Process(input, app.MediaWidths)
	if err != nil || result.RejectReason != "" || len(result.Renditions) == 0 {
		t.Fatalf("xử lý: %v %+v", err, result.RejectReason)
	}
	for _, rendition := range result.Renditions {
		if fields := metadataFields(t, rendition.Content); len(fields) != 0 {
			t.Errorf("%s %dpx còn %v", rendition.Format, rendition.Width, fields)
		}
		if bytes.Contains(rendition.Content, []byte("Exif\x00\x00")) {
			t.Errorf("%s %dpx còn khối Exif", rendition.Format, rendition.Width)
		}
	}
}

func Test_ac243_2_sinh_moi_chieu_rong_avif_webp_jpeg_khong_phong_to(t *testing.T) {
	result, err := newProcessor(t).Process(photoWithGps(t, 1200, 900), app.MediaWidths)
	if err != nil || result.Width != 1200 || result.Height != 900 {
		t.Fatalf("kích thước gốc: %v %dx%d", err, result.Width, result.Height)
	}
	var widths []int
	for i, rendition := range result.Renditions {
		if want := formats[i%3].format; rendition.Format != want {
			t.Errorf("bản %d: muốn %s, có %s", i, want, rendition.Format)
		}
		if rendition.Height != rendition.Width*3/4 {
			t.Errorf("%s %dpx sai tỉ lệ: cao %d", rendition.Format, rendition.Width, rendition.Height)
		}
		decoded, err := vips.NewImageFromBuffer(rendition.Content)
		if err != nil {
			t.Fatalf("%s %dpx không giải mã được: %v", rendition.Format, rendition.Width, err)
		}
		if decoded.Width() != rendition.Width || decoded.Height() != rendition.Height {
			t.Errorf("%s: khai %dx%d, thật %dx%d", rendition.Format, rendition.Width, rendition.Height, decoded.Width(), decoded.Height())
		}
		decoded.Close()
		widths = append(widths, rendition.Width)
	}
	if got := slices.Compact(widths); !slices.Equal(got, []int{320, 640, 1024, 1200}) {
		t.Fatalf("chiều rộng: %v", got)
	}
}

func TestAnhHongHoacQuaNhieuDiemAnhBiTuChoi(t *testing.T) {
	processor := newProcessor(t)
	if result, err := processor.Process(append([]byte{0xFF, 0xD8, 0xFF}, "not a jpeg"...), app.MediaWidths); err != nil ||
		result.RejectReason != domain.RejectUndecodable {
		t.Fatalf("ảnh hỏng: %v %q", err, result.RejectReason)
	}
	huge, err := vips.Black(10_000, 6_000)
	if err != nil {
		t.Fatal(err)
	}
	defer huge.Close()
	png, _, err := huge.ExportPng(&vips.PngExportParams{Compression: 9})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := processor.Process(png, app.MediaWidths); err != nil || result.RejectReason != domain.RejectTooLarge {
		t.Fatalf("ảnh quá lớn: %v %q", err, result.RejectReason)
	}
}
