package barcode

import (
	"errors"
	"image"
	"image/color"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
	"github.com/makiuchi-d/gozxing/qrcode"
)

var (
	viewBoxPattern = regexp.MustCompile(`viewBox="0 0 (\d+) (\d+)"`)
	rectPattern    = regexp.MustCompile(`<rect x="(\d+)" y="(\d+)" width="(\d+)" height="(\d+)"/>`)
)

// rasterize vẽ SVG (chỉ gồm rect đen trên nền trắng) thành ảnh xám, mỗi module scale×scale điểm ảnh.
func rasterize(t *testing.T, svg string, scale int) image.Image {
	t.Helper()
	box := viewBoxPattern.FindStringSubmatch(svg)
	if box == nil {
		t.Fatalf("thiếu viewBox: %s", svg)
	}
	number := func(text string) int { value, _ := strconv.Atoi(text); return value }
	width, height := number(box[1]), number(box[2])
	if height < 10 { // mã một chiều thấp quá thì kéo cao để reader dò được hàng
		height = 10
	}
	img := image.NewGray(image.Rect(0, 0, width*scale, height*scale))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for _, rect := range rectPattern.FindAllStringSubmatch(svg, -1) {
		x, y, rectWidth, rectHeight := number(rect[1]), number(rect[2]), number(rect[3]), number(rect[4])
		for row := y * scale; row < (y+rectHeight)*scale && row < img.Bounds().Dy(); row++ {
			for column := x * scale; column < (x+rectWidth)*scale; column++ {
				img.SetGray(column, row, color.Gray{})
			}
		}
	}
	return img
}

func decode(t *testing.T, reader gozxing.Reader, img image.Image) string {
	t.Helper()
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	result, err := reader.Decode(bitmap, map[gozxing.DecodeHintType]any{gozxing.DecodeHintType_PURE_BARCODE: true})
	if err != nil {
		t.Fatalf("giải mã: %v", err)
	}
	return result.GetText()
}

func Test_ac237_5_Code128VaQRGiaiMaLaiDungSKU(t *testing.T) {
	longSKU := "B1." + strings.Repeat("X", 59) + "_9"
	for _, sku := range []string{"B1-USB", longSKU} {
		code128, err := Renderer{}.SVG(KindCode128, sku)
		if err != nil {
			t.Fatal(err)
		}
		if got := decode(t, oned.NewCode128Reader(), rasterize(t, code128, 2)); got != sku {
			t.Errorf("Code128 %q giải ra %q", sku, got)
		}
		qrSVG, err := Renderer{}.SVG(KindQR, sku)
		if err != nil {
			t.Fatal(err)
		}
		if got := decode(t, qrcode.NewQRCodeReader(), rasterize(t, qrSVG, 4)); got != sku {
			t.Errorf("QR %q giải ra %q", sku, got)
		}
	}
}

func TestSVGTuChoiLoaiVaKyTuSai(t *testing.T) {
	if _, err := (Renderer{}).SVG("ean13", "A"); !errors.Is(err, ErrKindInvalid) {
		t.Fatalf("loại sai: %v", err)
	}
	for _, text := range []string{"", "A\n", "Đ"} {
		if _, err := (Renderer{}).SVG(KindQR, text); !errors.Is(err, ErrTextInvalid) {
			t.Errorf("%q: %v", text, err)
		}
	}
}
