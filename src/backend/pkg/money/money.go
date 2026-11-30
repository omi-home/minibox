// Package money biểu diễn tiền VND theo đồng bằng int64 và phân bổ theo phần dư lớn nhất (spec §2.5, BRD §6.4).
package money

import (
	"errors"
	"math/big"
	"sort"
)

// VND là số tiền theo đồng (âm được, vd. bút toán điều chỉnh). Cộng trừ dùng toán tử Go;
// giới hạn int64 (~9,2 × 10^18 đồng) vượt xa mọi số tiền thật nên không kiểm tràn.
type VND int64

// Allocate chia amount theo weights bằng phương pháp phần dư lớn nhất: mỗi phần nhận phần nguyên của amount × trọng số / tổng,
// số đồng lẻ còn lại chia mỗi phần tối đa 1 đồng theo phần dư giảm dần, hoà thì phần đứng trước được trước (xác định).
// Tổng các phần luôn bằng amount; phần mang dấu của amount. Tính trung gian bằng số nguyên lớn nên không tràn.
// Trả lỗi nếu weights rỗng, có trọng số âm hoặc tổng bằng 0.
func (amount VND) Allocate(weights []int64) ([]VND, error) {
	if len(weights) == 0 {
		return nil, errors.New("money: trọng số rỗng")
	}
	total := new(big.Int)
	for _, weight := range weights {
		if weight < 0 {
			return nil, errors.New("money: trọng số âm")
		}
		total.Add(total, big.NewInt(weight))
	}
	if total.Sign() == 0 {
		return nil, errors.New("money: tổng trọng số bằng 0")
	}

	absolute := new(big.Int).Abs(big.NewInt(int64(amount)))
	parts := make([]*big.Int, len(weights))
	remainders := make([]*big.Int, len(weights))
	remaining := new(big.Int).Set(absolute)
	for i, weight := range weights {
		parts[i], remainders[i] = new(big.Int).QuoRem(new(big.Int).Mul(absolute, big.NewInt(weight)), total, new(big.Int))
		remaining.Sub(remaining, parts[i])
	}
	// remaining < số phần nên mỗi phần nhận tối đa 1 đồng lẻ.
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(first, second int) bool { return remainders[order[first]].Cmp(remainders[order[second]]) > 0 })
	for _, i := range order[:remaining.Int64()] {
		parts[i].Add(parts[i], big.NewInt(1))
	}

	result := make([]VND, len(parts))
	for i, part := range parts {
		result[i] = VND(part.Int64())
		if amount < 0 {
			result[i] = -result[i]
		}
	}
	return result, nil
}
