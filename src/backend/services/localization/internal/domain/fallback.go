package domain

import "slices"

// FallbackChain dựng chuỗi fallback của code (spec §6.6): code → fallback → … → DefaultLocale, luôn kết thúc bằng DefaultLocale.
// fallbacks là mã locale → mã fallback (rỗng hoặc vắng = rơi về DefaultLocale). ok = false nếu gặp vòng.
func FallbackChain(code string, fallbacks map[string]string) (chain []string, ok bool) {
	for current := code; current != ""; current = fallbacks[current] {
		if slices.Contains(chain, current) {
			return nil, false
		}
		chain = append(chain, current)
	}
	if !slices.Contains(chain, DefaultLocale) {
		chain = append(chain, DefaultLocale)
	}
	return chain, true
}

// ValidateFallback kiểm việc đặt fallback của code thành fallbackCode trên fallback hiện tại của mọi locale (DB chỉ chặn tự
// trỏ): rỗng luôn hợp lệ; còn lại fallback phải tồn tại và không tạo vòng. Lỗi: ErrLocaleFallbackNotFound, ErrLocaleFallbackCycle.
func ValidateFallback(code, fallbackCode string, fallbacks map[string]string) error {
	if fallbackCode == "" {
		return nil
	}
	if _, ok := fallbacks[fallbackCode]; !ok {
		return ErrLocaleFallbackNotFound
	}
	next := make(map[string]string, len(fallbacks)+1)
	for localeCode, localeFallback := range fallbacks {
		next[localeCode] = localeFallback
	}
	next[code] = fallbackCode
	if _, ok := FallbackChain(code, next); !ok {
		return ErrLocaleFallbackCycle
	}
	return nil
}
