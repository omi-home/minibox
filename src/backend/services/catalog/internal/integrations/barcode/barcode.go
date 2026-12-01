// Package barcode vẽ mã vạch Code128 và QR thành SVG (cài query.BarcodeRenderer, ac237_5). Code128 bộ B tự sinh theo bảng
// ký hiệu chuẩn; QR mức sửa lỗi M qua gozxing. SVG chỉ gồm <rect> nguyên module (shape-rendering crispEdges) để in tem rõ nét.
// Chạy cục bộ, không gọi dịch vụ ngoài nên không cần bản giả.
package barcode

import (
	"errors"
	"fmt"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// Loại mã (khớp query.BarcodeCode128, query.BarcodeQR).
const (
	KindCode128 = "code128"
	KindQR      = "qr"
)

// ErrTextInvalid là lỗi khi text rỗng hoặc có ký tự ngoài ASCII in được (SKU luôn hợp lệ nên chỉ gặp khi gọi sai).
var ErrTextInvalid = errors.New("barcode: chỉ nhận ASCII in được")

// ErrKindInvalid là lỗi khi loại mã không phải KindCode128/KindQR.
var ErrKindInvalid = errors.New("barcode: loại mã không hợp lệ")

// code128Patterns là độ rộng vạch/khoảng của 107 ký hiệu Code 128 (0..102 dữ liệu, 103..105 start A/B/C, 106 stop).
var code128Patterns = []string{
	"212222", "222122", "222221", "121223", "121322", "131222", "122213", "122312", "132212", "221213",
	"221312", "231212", "112232", "122132", "122231", "113222", "123122", "123221", "223211", "221132",
	"221231", "213212", "223112", "312131", "311222", "321122", "321221", "312212", "322112", "322211",
	"212123", "212321", "232121", "111323", "131123", "131321", "112313", "132113", "132311", "211313",
	"231113", "231311", "112133", "112331", "132131", "113123", "113321", "133121", "313121", "211331",
	"231131", "213113", "213311", "213131", "311123", "311321", "331121", "312113", "312311", "332111",
	"314111", "221411", "431111", "111224", "111422", "121124", "121421", "141122", "141221", "112214",
	"112412", "122114", "122411", "142112", "142211", "241211", "221114", "413111", "241112", "134111",
	"111242", "121142", "121241", "114212", "124112", "124211", "411212", "421112", "421211", "212141",
	"214121", "412121", "111143", "111341", "131141", "114113", "114311", "411113", "411311", "113141",
	"114131", "311141", "411131", "211412", "211214", "211232", "2331112",
}

const (
	startB    = 104
	stop      = 106
	quietZone = 10
	barHeight = 50
	qrMargin  = 4
)

// Renderer vẽ mã vạch; zero value dùng được, không giữ trạng thái nên dùng chung an toàn giữa goroutine.
type Renderer struct{}

// SVG trả SVG của mã kind cho text. Lỗi: ErrTextInvalid, ErrKindInvalid, lỗi mã hoá QR.
func (Renderer) SVG(kind, text string) (string, error) {
	if text == "" || strings.ContainsFunc(text, func(character rune) bool { return character < ' ' || character > '~' }) {
		return "", ErrTextInvalid
	}
	switch kind {
	case KindCode128:
		return code128(text), nil
	case KindQR:
		return qr(text)
	default:
		return "", ErrKindInvalid
	}
}

func code128(text string) string {
	symbols := []int{startB}
	checksum := startB
	for position, character := range []byte(text) {
		symbols = append(symbols, int(character-' '))
		checksum += int(character-' ') * (position + 1)
	}
	symbols = append(symbols, checksum%103, stop)

	var rects strings.Builder
	x := quietZone
	for _, symbol := range symbols {
		for position, width := range code128Patterns[symbol] {
			module := int(width - '0')
			if position%2 == 0 { // vị trí chẵn là vạch, lẻ là khoảng trắng
				fmt.Fprintf(&rects, `<rect x="%d" y="0" width="%d" height="%d"/>`, x, module, barHeight)
			}
			x += module
		}
	}
	return document(x+quietZone, barHeight, rects.String())
}

func qr(text string) (string, error) {
	hints := map[gozxing.EncodeHintType]any{gozxing.EncodeHintType_ERROR_CORRECTION: "M", gozxing.EncodeHintType_MARGIN: qrMargin}
	matrix, err := qrcode.NewQRCodeWriter().Encode(text, gozxing.BarcodeFormat_QR_CODE, 0, 0, hints)
	if err != nil {
		return "", fmt.Errorf("barcode: mã hoá QR: %w", err)
	}
	size := matrix.GetWidth() // đã gồm vùng trống qrMargin module
	var rects strings.Builder
	for y := range size {
		for x := 0; x < size; x++ {
			if !matrix.Get(x, y) {
				continue
			}
			start := x
			for x+1 < size && matrix.Get(x+1, y) {
				x++
			}
			fmt.Fprintf(&rects, `<rect x="%d" y="%d" width="%d" height="1"/>`, start, y, x-start+1)
		}
	}
	return document(size, size, rects.String()), nil
}

func document(width, height int, rects string) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`+
		`<rect width="%d" height="%d" fill="#fff"/><g fill="#000">%s</g></svg>`, width, height, width, height, rects)
}
