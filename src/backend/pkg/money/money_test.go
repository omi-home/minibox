package money

import (
	"math"
	"math/big"
	"slices"
	"testing"
	"testing/quick"
)

func TestAllocateViDu(t *testing.T) {
	for _, testCase := range []struct {
		amount  VND
		weights []int64
		want    []VND
	}{
		{100, []int64{1, 1, 1}, []VND{34, 33, 33}},     // hoà phần dư → phần đầu được trước
		{-100, []int64{1, 1, 1}, []VND{-34, -33, -33}}, // giữ dấu
		{10, []int64{0, 3, 7}, []VND{0, 3, 7}},         // trọng số 0 nhận 0
		{5, []int64{1, 2}, []VND{2, 3}},                // 1.67/3.33 → phần dư lớn hơn ở phần 1
		{math.MaxInt64, []int64{math.MaxInt64, math.MaxInt64}, []VND{math.MaxInt64/2 + 1, math.MaxInt64 / 2}},
		{math.MinInt64 + 1, []int64{1}, []VND{math.MinInt64 + 1}},
	} {
		parts, err := testCase.amount.Allocate(testCase.weights)
		if err != nil || !slices.Equal(parts, testCase.want) {
			t.Errorf("%d %v: %v %v, muốn %v", testCase.amount, testCase.weights, parts, err, testCase.want)
		}
	}
}

func TestAllocateLoi(t *testing.T) {
	for _, weight := range [][]int64{nil, {1, -1}, {0, 0}} {
		if _, err := VND(10).Allocate(weight); err == nil {
			t.Errorf("%v phải lỗi", weight)
		}
	}
}

// Bất biến (spec §2.5): tổng phần = số tiền; mỗi phần lệch tỉ lệ chính xác < 1 đồng; cùng dấu; xác định.
func Test_ac187_6_allocate_tong_cac_phan_bang_tong_goc(t *testing.T) {
	property := func(amount int64, rawWeights []uint32) bool {
		if len(rawWeights) == 0 || amount == math.MinInt64 {
			return true
		}
		weights := make([]int64, len(rawWeights))
		var sum int64
		for i, weight := range rawWeights {
			weights[i] = int64(weight)
			sum += int64(weight)
		}
		if sum == 0 {
			return true
		}
		parts, err := VND(amount).Allocate(weights)
		if err != nil {
			return false
		}
		again, _ := VND(amount).Allocate(weights)
		if !slices.Equal(parts, again) {
			return false
		}
		var total int64
		for i, part := range parts {
			total += int64(part)
			if (amount >= 0) != (part >= 0) && part != 0 {
				return false
			}
			// |part − amount·weight/sum| < 1  ⇔  |part·sum − amount·weight| < sum
			deviation := new(big.Int).Sub(new(big.Int).Mul(big.NewInt(int64(part)), big.NewInt(sum)), new(big.Int).Mul(big.NewInt(amount), big.NewInt(weights[i])))
			if deviation.Abs(deviation).Cmp(big.NewInt(sum)) >= 0 {
				return false
			}
		}
		return total == amount
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 5000}); err != nil {
		t.Fatal(err)
	}
}
