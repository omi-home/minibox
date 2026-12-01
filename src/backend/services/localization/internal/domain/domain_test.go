package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNewLocaleNhanMaBcp47VaTaoOTrangThaiTat(t *testing.T) {
	for _, code := range []string{"vi", "en", "zh-Hant", "pt-BR"} {
		fallback := DefaultLocale
		if code == DefaultLocale {
			fallback = ""
		}
		locale, err := NewLocale(code, "  Tên  ", 3, fallback)
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		if locale.Code() != code || locale.Name() != "Tên" || locale.Enabled() || locale.Version() != 0 {
			t.Fatalf("%s: %+v", code, locale)
		}
	}
}

func TestNewLocaleTuChoiDuLieuSai(t *testing.T) {
	type testCase struct {
		name, code, localeName, fallback string
		want                             error
	}
	for _, testCase := range []testCase{
		{"mã rỗng", "", "Tên", "", ErrLocaleCodeInvalid},
		{"mã viết hoa", "VI", "Tên", "", ErrLocaleCodeInvalid},
		{"mã gạch dưới", "vi_VN", "Tên", "", ErrLocaleCodeInvalid},
		{"mã một chữ", "e", "Tên", "", ErrLocaleCodeInvalid},
		{"mã cụt", "vi-", "Tên", "", ErrLocaleCodeInvalid},
		{"tên rỗng", "ja", "  ", "", ErrLocaleNameInvalid},
		{"tên quá dài", "ja", strings.Repeat("a", LocaleNameMaxLength+1), "", ErrLocaleNameInvalid},
		{"fallback chính nó", "ja", "日本語", "ja", ErrLocaleFallbackInvalid},
		{"fallback sai dạng", "ja", "日本語", "EN", ErrLocaleFallbackInvalid},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := NewLocale(testCase.code, testCase.localeName, 0, testCase.fallback); !errors.Is(err, testCase.want) {
				t.Fatalf("err = %v, muốn %v", err, testCase.want)
			}
		})
	}
}

func TestLocaleUpdateDoiTrangThaiVaKhoaLocaleMacDinh(t *testing.T) {
	japanese, err := NewLocale("ja", "日本語", 2, "en")
	if err != nil {
		t.Fatal(err)
	}
	if err := japanese.Update(" Nihongo ", true, 5, ""); err != nil {
		t.Fatal(err)
	}
	if japanese.Name() != "Nihongo" || !japanese.Enabled() || japanese.SortOrder() != 5 || japanese.FallbackCode() != "" {
		t.Fatalf("sau Update: %+v", japanese)
	}
	if err := japanese.Update("x", true, 0, "ja"); !errors.Is(err, ErrLocaleFallbackInvalid) {
		t.Fatalf("fallback chính nó: %v", err)
	}
	if japanese.Name() != "Nihongo" {
		t.Fatal("Update lỗi không được đổi locale")
	}

	vietnamese := RestoreLocale(DefaultLocale, "Tiếng Việt", true, 0, "", 0)
	if err := vietnamese.Update("Tiếng Việt", false, 0, ""); !errors.Is(err, ErrDefaultLocaleLocked) {
		t.Fatalf("tắt vi: %v", err)
	}
	if err := vietnamese.Update("Tiếng Việt", true, 0, "en"); !errors.Is(err, ErrDefaultLocaleLocked) {
		t.Fatalf("đặt fallback cho vi: %v", err)
	}
}

func TestFallbackChainKetThucOViVaPhatHienVong(t *testing.T) {
	fallbacks := map[string]string{"vi": "", "en": "vi", "ja": "en", "ko": "", "x": "y", "y": "x"}
	type testCase struct {
		code   string
		want   []string
		wantOK bool
	}
	for _, testCase := range []testCase{
		{"ja", []string{"ja", "en", "vi"}, true},
		{"ko", []string{"ko", "vi"}, true},
		{"vi", []string{"vi"}, true},
		{"fr", []string{"fr", "vi"}, true}, // không có trong danh sách: chỉ chính nó rồi vi
		{"x", nil, false},
	} {
		chain, ok := FallbackChain(testCase.code, fallbacks)
		if ok != testCase.wantOK || !slices.Equal(chain, testCase.want) {
			t.Errorf("FallbackChain(%s) = %v %v, muốn %v %v", testCase.code, chain, ok, testCase.want, testCase.wantOK)
		}
	}
}

func TestValidateFallbackTuChoiVongVaLocaleKhongCo(t *testing.T) {
	fallbacks := map[string]string{"vi": "", "en": "vi", "ja": "en", "ko": ""}
	type testCase struct {
		code, fallback string
		want           error
	}
	for _, testCase := range []testCase{
		{"en", "ja", ErrLocaleFallbackCycle},
		{"ko", "fr", ErrLocaleFallbackNotFound},
		{"ko", "ja", nil},
		{"ko", "", nil},
	} {
		if err := ValidateFallback(testCase.code, testCase.fallback, fallbacks); !errors.Is(err, testCase.want) {
			t.Errorf("ValidateFallback(%s → %s) = %v, muốn %v", testCase.code, testCase.fallback, err, testCase.want)
		}
	}
	if fallbacks["en"] != "vi" {
		t.Fatal("ValidateFallback không được sửa map của bên gọi")
	}
}

func TestUIMessageNhapRoiXuatBan(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	message, err := NewUIMessage("id-1", "shop", "cart.title", "en", "Cart", now)
	if err != nil {
		t.Fatal(err)
	}
	if !message.PublishedAt().IsZero() || !message.HasPendingChanges() {
		t.Fatal("chuỗi mới chưa được công khai")
	}
	if !message.Publish(now) || message.PublishedText() != "Cart" || message.PublishedAt() != now {
		t.Fatal("xuất bản phải chép nháp sang công khai")
	}
	if message.Publish(now) {
		t.Fatal("xuất bản lại khi không đổi là no-op")
	}
	if err := message.Edit("Basket", now); err != nil {
		t.Fatal(err)
	}
	if message.PublishedText() != "Cart" {
		t.Fatal("sửa nháp không đổi bản công khai")
	}
	if !message.Publish(now) || message.PublishedText() != "Basket" {
		t.Fatal("xuất bản bản nháp mới")
	}
}

func TestUIMessageTuChoiDuLieuSai(t *testing.T) {
	now := time.Now()
	type testCase struct {
		name, namespace, key, locale, text string
		want                               error
	}
	for _, testCase := range []testCase{
		{"nội dung rỗng", "shop", "k", "vi", "", ErrMessageTextInvalid},
		{"namespace viết hoa", "Shop", "k", "vi", "x", ErrMessageKeyInvalid},
		{"key có khoảng trắng", "shop", "a b", "vi", "x", ErrMessageKeyInvalid},
		{"locale sai", "shop", "k", "VI", "x", ErrLocaleCodeInvalid},
		{"quá 10000 ký tự", "shop", "k", "vi", strings.Repeat("ạ", MessageTextMaxLength+1), ErrMessageTextInvalid},
		{"đúng 10000 ký tự Unicode", "shop", "k", "vi", strings.Repeat("ạ", MessageTextMaxLength), nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := NewUIMessage("id", testCase.namespace, testCase.key, testCase.locale, testCase.text, now); !errors.Is(err, testCase.want) {
				t.Fatalf("err = %v, muốn %v", err, testCase.want)
			}
		})
	}
	message, _ := NewUIMessage("id", "shop", "k", "vi", "x", now)
	if err := message.Edit("", now); !errors.Is(err, ErrMessageTextInvalid) || message.DraftText() != "x" {
		t.Fatalf("Edit rỗng: %v, nháp %q", err, message.DraftText())
	}
}
