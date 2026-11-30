// Package quantity biểu diễn số lượng không âm kèm đơn vị đã chuẩn hoá (kg, hộp, …), số học chính xác bằng số nguyên.
package quantity

import (
	"errors"
	"strings"
)

// Scale là số phần của một đơn vị: Quantity lưu theo phần nghìn (3 chữ số thập phân, vd. 1,25 kg = 1250).
const Scale = 1000

// Quantity là số lượng không âm theo phần nghìn của Unit. Giá trị zero không hợp lệ; tạo bằng New.
type Quantity struct {
	milli int64
	unit  string
}

// ErrUnitMismatch: cộng/trừ hai số lượng khác đơn vị.
var ErrUnitMismatch = errors.New("quantity: khác đơn vị")

// ErrNegative: số lượng âm (kể cả kết quả phép trừ).
var ErrNegative = errors.New("quantity: số lượng âm")

// New tạo số lượng milli phần nghìn của unit. unit được bỏ khoảng trắng hai đầu và viết thường ("Kg " = "kg").
// Trả ErrNegative nếu milli < 0, lỗi nếu unit rỗng.
func New(milli int64, unit string) (Quantity, error) {
	unit = strings.ToLower(strings.TrimSpace(unit))
	if unit == "" {
		return Quantity{}, errors.New("quantity: thiếu đơn vị")
	}
	if milli < 0 {
		return Quantity{}, ErrNegative
	}
	return Quantity{milli, unit}, nil
}

// Milli trả số lượng theo phần nghìn đơn vị.
func (quantity Quantity) Milli() int64 { return quantity.milli }

// Unit trả đơn vị đã chuẩn hoá.
func (quantity Quantity) Unit() string { return quantity.unit }

// Add trả quantity + other; trả ErrUnitMismatch nếu khác đơn vị.
func (quantity Quantity) Add(other Quantity) (Quantity, error) {
	if quantity.unit != other.unit {
		return Quantity{}, ErrUnitMismatch
	}
	return Quantity{quantity.milli + other.milli, quantity.unit}, nil
}

// Sub trả quantity − other; trả ErrUnitMismatch nếu khác đơn vị, ErrNegative nếu kết quả âm.
func (quantity Quantity) Sub(other Quantity) (Quantity, error) {
	if quantity.unit != other.unit {
		return Quantity{}, ErrUnitMismatch
	}
	if other.milli > quantity.milli {
		return Quantity{}, ErrNegative
	}
	return Quantity{quantity.milli - other.milli, quantity.unit}, nil
}
