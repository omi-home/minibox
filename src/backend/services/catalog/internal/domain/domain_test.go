package domain

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

func vi(slug string) Translation { return Translation{Locale: "vi", Name: "Đèn ngủ", Slug: slug} }

func en(slug string) Translation {
	return Translation{Locale: "en", Name: "Night lights", Description: "Lamps", Slug: slug}
}

func newCategory(t *testing.T, id, parentID string, texts ...Translation) *Category {
	t.Helper()
	if len(texts) == 0 {
		texts = []Translation{vi("den-ngu-" + id)}
	}
	category, err := NewCategory(id, parentID, 0, texts, now)
	if err != nil {
		t.Fatal(err)
	}
	return category
}

func redirects(history []SlugRedirect) []string {
	var result []string
	for _, redirect := range history {
		result = append(result, redirect.Locale+":"+redirect.Slug)
	}
	return result
}

func TestCategoryCanBanDichViVaCatKhoangTrang(t *testing.T) {
	if _, err := NewCategory("c", "", 0, []Translation{en("night")}, now); !errors.Is(err, ErrCategoryDefaultTranslationMissing) {
		t.Fatalf("thiếu vi: %v", err)
	}
	category := newCategory(t, "c", "", Translation{Locale: "vi", Name: "  Đèn ngủ ", Description: "  ", Slug: "den-ngu"}, en("night"))
	if text := category.Translations()[0]; text.Name != "Đèn ngủ" || text.Description != "" {
		t.Fatalf("chưa chuẩn hoá: %+v", text)
	}
	if events := category.PullEvents(); len(events) != 1 || events[0].Action != "CategoryCreated" {
		t.Fatalf("event: %+v", events)
	}
}

func TestCategoryTuChoiBanDichSai(t *testing.T) {
	type testCase struct{ locale, name, slug string }
	for _, testCase := range []testCase{
		{"VI", "Đèn", "den"}, {"vi", " ", "den"}, {"vi", "Đèn", "Den"}, {"vi", "Đèn", "den ngu"}, {"vi", "Đèn", "den/ngu"},
		{"vi", "Đèn", "-den"}, {"vi", "Đèn", "den\n"}, {"vi\n", "Đèn", "den"},
	} {
		texts := []Translation{{Locale: testCase.locale, Name: testCase.name, Slug: testCase.slug}, vi("den-ngu")}
		if _, err := NewCategory("c", "", 0, texts, now); !errors.Is(err, ErrCategoryTranslationInvalid) {
			t.Errorf("%+v: %v", testCase, err)
		}
	}
}

func TestSlugChuKhongLatinVaLocaleTrung(t *testing.T) {
	if _, err := NewCategory("c", "", 0, []Translation{vi("den"), {Locale: "ja", Name: "照明", Slug: "照明-ランプ"}}, now); err != nil {
		t.Fatalf("slug CJK: %v", err)
	}
	if _, err := NewCategory("c", "", 0, []Translation{vi("den"), vi("khac")}, now); !errors.Is(err, ErrCategoryTranslationInvalid) {
		t.Fatalf("locale trùng: %v", err)
	}
}

func TestDoiSlugLuuLichSu(t *testing.T) {
	category := newCategory(t, "c", "", vi("den-ngu"), en("night-lights"))
	if err := category.Update(1, []Translation{vi("den-ngu-moi"), en("night-lights")}, now); err != nil {
		t.Fatal(err)
	}
	if got := redirects(category.SlugHistory()); !slices.Equal(got, []string{"vi:den-ngu"}) {
		t.Fatalf("lịch sử sau đổi slug: %v", got)
	}
	if err := category.Update(1, []Translation{vi("den-ngu")}, now); err != nil {
		t.Fatal(err)
	}
	if got := redirects(category.SlugHistory()); !slices.Equal(got, []string{"vi:den-ngu-moi", "en:night-lights"}) {
		t.Fatalf("lấy lại slug cũ và bỏ en: %v", got)
	}
	if len(category.Translations()) != 1 || category.SortOrder() != 1 {
		t.Fatalf("bản dịch/thứ tự: %+v %d", category.Translations(), category.SortOrder())
	}
}

func Test_ac236_1_DiChuyenVaoChinhNoHoacConChauBiChan(t *testing.T) {
	root, child, grandchild := newCategory(t, "root", ""), newCategory(t, "child", "root"), newCategory(t, "grandchild", "child")
	parents := map[string]string{"root": "", "child": "root", "grandchild": "child"}
	for _, parentID := range []string{"root", "grandchild"} {
		if err := root.MoveTo(parentID, parents, now); !errors.Is(err, ErrCategoryCycle) {
			t.Fatalf("chuyển root vào %s: %v", parentID, err)
		}
	}
	if root.ParentID() != "" {
		t.Fatal("root bị đổi cha khi lỗi")
	}
	if err := grandchild.MoveTo("root", parents, now); err != nil || grandchild.ParentID() != "root" {
		t.Fatalf("chuyển cháu lên root: %v", err)
	}
	if err := child.MoveTo("", parents, now); err != nil {
		t.Fatalf("lên gốc: %v", err)
	}
}

func Test_ac236_1_DuLieuCoVongKhongLapVoHan(t *testing.T) {
	category := newCategory(t, "c", "")
	if err := category.MoveTo("a", map[string]string{"a": "b", "b": "a", "c": ""}, now); !errors.Is(err, ErrCategoryCycle) {
		t.Fatalf("vòng sẵn có: %v", err)
	}
}

func TestXoaMemDanhMuc(t *testing.T) {
	category := newCategory(t, "c", "")
	if err := category.Archive(true, now); !errors.Is(err, ErrCategoryHasActiveChildren) {
		t.Fatalf("còn con: %v", err)
	}
	if err := category.Archive(false, now); err != nil || category.ArchivedAt() == nil {
		t.Fatalf("xóa: %v", err)
	}
	if err := category.Update(0, []Translation{vi("den")}, now); !errors.Is(err, ErrCategoryArchived) {
		t.Fatalf("sửa sau xóa: %v", err)
	}
	if err := category.MoveTo("", nil, now); !errors.Is(err, ErrCategoryArchived) {
		t.Fatalf("chuyển sau xóa: %v", err)
	}
}

func TestTaxonKiemLoaiVaBanDich(t *testing.T) {
	if _, err := NewTaxon("t", "category", 0, []Translation{vi("qua")}); !errors.Is(err, ErrTaxonKindInvalid) {
		t.Fatalf("loại lạ: %v", err)
	}
	if _, err := NewTaxon("t", TaxonKindTag, 0, []Translation{en("gifts")}); !errors.Is(err, ErrTaxonDefaultTranslationMissing) {
		t.Fatalf("thiếu vi: %v", err)
	}
	if _, err := NewTaxon("t", TaxonKindTag, 0, []Translation{{Locale: "vi", Name: "Quà", Slug: "Qua"}}); !errors.Is(err, ErrTaxonTranslationInvalid) {
		t.Fatalf("slug hoa: %v", err)
	}
	taxon, err := NewTaxon("t", TaxonKindCollection, 0, []Translation{vi("qua-tang"), en("gifts")})
	if err != nil {
		t.Fatal(err)
	}
	if err := taxon.Update(1, []Translation{vi("qua-tang-moi")}, now); err != nil {
		t.Fatal(err)
	}
	if got := redirects(taxon.SlugHistory()); !slices.Equal(got, []string{"vi:qua-tang", "en:gifts"}) {
		t.Fatalf("lịch sử: %v", got)
	}
	taxon.Archive(now)
	taxon.Archive(now)
	if err := taxon.Update(0, []Translation{vi("qua")}, now); !errors.Is(err, ErrTaxonArchived) {
		t.Fatalf("sửa sau xóa: %v", err)
	}
	if events := taxon.PullEvents(); len(events) != 3 {
		t.Fatalf("Created + Updated + Archived một lần, có %d", len(events))
	}
}

func viLabels(label string) []Label { return []Label{{Locale: "vi", Label: label}} }

func power(variant bool) AttributeSpec {
	return AttributeSpec{Code: "power-source", DataType: AttributeSelect, Required: true, Variant: variant,
		Labels: []Label{{Locale: "vi", Label: "Nguồn điện"}, {Locale: "en", Label: "Power source"}},
		Values: []AttributeValueSpec{{Code: "usb", Labels: viLabels("USB")}, {Code: "battery", Labels: []Label{{Locale: "vi", Label: "Pin"}, {Locale: "en", Label: "Battery"}}}}}
}

func wattage() AttributeSpec {
	return AttributeSpec{Code: "wattage", DataType: AttributeNumber, Unit: "W", Labels: viLabels("Công suất")}
}

func sequence() func() string {
	next := 0
	return func() string { next++; return fmt.Sprintf("id-%d", next) }
}

func TestNhomSanPhamGiuThuTuThuocTinh(t *testing.T) {
	productType, err := NewProductType("lamp-id", "lamp", 0, viLabels("Đèn"), []AttributeSpec{power(true), wattage()}, sequence())
	if err != nil {
		t.Fatal(err)
	}
	attributes := productType.Attributes()
	if len(attributes) != 2 || attributes[0].Code != "power-source" || !attributes[0].Variant || !attributes[0].Required ||
		attributes[0].Values[1].Code != "battery" || attributes[1].Unit != "W" {
		t.Fatalf("bộ thuộc tính: %+v", attributes)
	}
}

func TestNhomSanPhamTuChoiDuLieuSai(t *testing.T) {
	type testCase struct {
		name       string
		code       string
		names      []Label
		attributes []AttributeSpec
		want       error
	}
	with := func(change func(*AttributeSpec), base AttributeSpec) []AttributeSpec {
		change(&base)
		return []AttributeSpec{base}
	}
	for _, testCase := range []testCase{
		{"mã hoa", "Lamp", viLabels("Đèn"), nil, ErrProductTypeCodeInvalid},
		{"mã khoảng trắng", "den led", viLabels("Đèn"), nil, ErrProductTypeCodeInvalid},
		{"mã xuống dòng", "lamp\n", viLabels("Đèn"), nil, ErrProductTypeCodeInvalid},
		{"tên thiếu vi", "lamp", []Label{{Locale: "en", Label: "Lamp"}}, nil, ErrProductTypeDefaultTranslationMissing},
		{"nhãn thuộc tính thiếu vi", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) { spec.Labels = []Label{{Locale: "en", Label: "W"}} }, wattage()), ErrProductTypeDefaultTranslationMissing},
		{"nhãn giá trị thiếu vi", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) {
			spec.Values = []AttributeValueSpec{{Code: "usb", Labels: []Label{{Locale: "en", Label: "USB"}}}}
		}, power(false)), ErrProductTypeDefaultTranslationMissing},
		{"mã thuộc tính hoa", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) { spec.Code = "Watt" }, wattage()), ErrProductTypeAttributeInvalid},
		{"kiểu lạ", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) { spec.DataType = "date" }, wattage()), ErrProductTypeAttributeInvalid},
		{"đơn vị ngoài number", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) { spec.DataType = AttributeText }, wattage()), ErrProductTypeAttributeInvalid},
		{"đơn vị dài", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) { spec.Unit = "WWWWWWWWWWWWWWWWWWWWW" }, wattage()), ErrProductTypeAttributeInvalid},
		{"number có giá trị", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) { spec.Values = []AttributeValueSpec{{Code: "w5", Labels: viLabels("5W")}} }, wattage()), ErrProductTypeAttributeInvalid},
		{"select không giá trị", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) { spec.Values = nil }, power(false)), ErrProductTypeAttributeInvalid},
		{"giá trị trùng", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) {
			spec.Values = []AttributeValueSpec{{Code: "usb", Labels: viLabels("USB")}, {Code: "usb", Labels: viLabels("USB 2")}}
		}, power(false)), ErrProductTypeAttributeInvalid},
		{"nhãn rỗng", "lamp", viLabels("Đèn"), with(func(spec *AttributeSpec) { spec.Labels = viLabels(" ") }, wattage()), ErrProductTypeAttributeInvalid},
		{"mã thuộc tính trùng", "lamp", viLabels("Đèn"), []AttributeSpec{wattage(), wattage()}, ErrProductTypeAttributeInvalid},
		{"biến thể kiểu number", "pot", viLabels("Chậu"), with(func(spec *AttributeSpec) { spec.Variant = true }, wattage()), ErrProductTypeVariantRequiresSelect},
		{"biến thể kiểu multi_select", "pot", viLabels("Chậu"), with(func(spec *AttributeSpec) { spec.Variant, spec.DataType = true, AttributeMultiSelect }, power(false)), ErrProductTypeVariantRequiresSelect},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := NewProductType("id", testCase.code, 0, testCase.names, testCase.attributes, sequence()); !errors.Is(err, testCase.want) {
				t.Fatalf("muốn %v, có %v", testCase.want, err)
			}
		})
	}
}

func TestSuaNhomKhopTheoMaGiuId(t *testing.T) {
	productType, err := NewProductType("lamp-id", "lamp", 0, viLabels("Đèn"), []AttributeSpec{power(false), wattage()}, sequence())
	if err != nil {
		t.Fatal(err)
	}
	before := productType.Attributes()[0]
	drainage := AttributeSpec{Code: "drainage", DataType: AttributeBoolean, Required: true, Labels: viLabels("Thoát nước")}
	changed := power(true)
	changed.Values = []AttributeValueSpec{{Code: "solar", Labels: viLabels("Mặt trời")}, {Code: "usb", Labels: viLabels("Cổng USB")}}
	if err := productType.Update(2, viLabels("Đèn trang trí"), []AttributeSpec{drainage, changed}, nil, func() string { return "new" }); err != nil {
		t.Fatal(err)
	}
	after := productType.Attributes()
	if after[0].Code != "drainage" || after[1].ID != before.ID || !after[1].Variant {
		t.Fatalf("thuộc tính: %+v", after)
	}
	if values := after[1].Values; values[0].Code != "solar" || values[1].ID != before.Values[0].ID || values[1].Labels[0].Label != "Cổng USB" {
		t.Fatalf("giá trị: %+v", values)
	}
	if productType.SortOrder() != 2 || len(productType.PullEvents()) != 2 {
		t.Fatal("thứ tự hoặc event sai")
	}
}

func TestSuaNhomChanThuocTinhDangDung(t *testing.T) {
	productType, err := NewProductType("lamp-id", "lamp", 0, viLabels("Đèn"), []AttributeSpec{power(false), wattage()}, sequence())
	if err != nil {
		t.Fatal(err)
	}
	powerID, wattageID := productType.Attributes()[0].ID, productType.Attributes()[1].ID
	withoutBattery := power(false)
	withoutBattery.Values = withoutBattery.Values[:1]
	type testCase struct {
		name       string
		attributes []AttributeSpec
		inUse      []AttributeUsage
		want       error
	}
	for _, testCase := range []testCase{
		{"bỏ thuộc tính đang dùng", []AttributeSpec{power(false)}, []AttributeUsage{{wattageID, "5"}}, ErrProductTypeAttributeInUse},
		{"bỏ giá trị đang dùng", []AttributeSpec{withoutBattery, wattage()}, []AttributeUsage{{powerID, "battery"}}, ErrProductTypeAttributeInUse},
		{"đổi cờ biến thể đang dùng", []AttributeSpec{power(true), wattage()}, []AttributeUsage{{powerID, "usb"}}, ErrProductTypeAttributeInUse},
		{"bỏ giá trị chưa dùng", []AttributeSpec{withoutBattery, wattage()}, []AttributeUsage{{powerID, "usb"}}, nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if err := productType.Update(0, viLabels("Đèn"), testCase.attributes, testCase.inUse, sequence()); !errors.Is(err, testCase.want) {
				t.Fatalf("muốn %v, có %v", testCase.want, err)
			}
		})
	}
}

func TestHoSoAnToanCuaNhom(t *testing.T) {
	productType, err := NewProductType("id", "lamp", 0, viLabels("Đèn"), nil, sequence())
	if err != nil {
		t.Fatal(err)
	}
	if err := productType.SetSafety(true, []LocalizedText{{Locale: "en", Text: "Small parts"}}); !errors.Is(err, ErrProductTypeWarningInvalid) {
		t.Fatalf("thiếu vi: %v", err)
	}
	if err := productType.SetSafety(true, []LocalizedText{{Locale: "vi", Text: " Chi tiết nhỏ "}, {Locale: "en", Text: "Small parts"}}); err != nil {
		t.Fatal(err)
	}
	if !productType.RequiresSafetyInfo() || productType.Warnings()[0].Text != "Chi tiết nhỏ" {
		t.Fatalf("hồ sơ: %+v", productType.Warnings())
	}
	if err := productType.SetSafety(false, nil); err != nil || len(productType.Warnings()) != 0 {
		t.Fatalf("xoá cảnh báo: %v", err)
	}
	productType.Archive(now)
	if err := productType.SetSafety(true, nil); !errors.Is(err, ErrProductTypeArchived) {
		t.Fatalf("sau xóa: %v", err)
	}
}

func TestChuoiFallbackVaChonBanDich(t *testing.T) {
	replicas := map[string]LocaleReplica{"vi": {Enabled: true}, "en": {Enabled: true, Fallback: "vi"}, "pt-BR": {Enabled: true, Fallback: "pt"},
		"pt": {Enabled: true}, "ja": {Enabled: false}, "x1": {Enabled: true, Fallback: "x2"}, "x2": {Enabled: true, Fallback: "x1"}}
	type testCase struct {
		locale string
		want   []string
	}
	for _, testCase := range []testCase{
		{"pt-BR", []string{"pt-BR", "pt", "vi"}}, {"en", []string{"en", "vi"}}, {"ja", []string{"vi"}}, {"ko", []string{"vi"}},
		{"x1", []string{"x1", "vi"}},
	} {
		if got := LocaleChain(testCase.locale, replicas); !slices.Equal(got, testCase.want) {
			t.Errorf("LocaleChain(%s) = %v", testCase.locale, got)
		}
	}
	type row struct{ key, locale string }
	best := PickPerKey([]row{{"a", "vi"}, {"a", "en"}, {"b", "vi"}, {"c", "ja"}}, func(r row) string { return r.key },
		func(r row) string { return r.locale }, []string{"en", "vi"})
	if len(best) != 2 || best["a"].locale != "en" || best["b"].locale != "vi" {
		t.Fatalf("PickPerKey: %v", best)
	}
}
