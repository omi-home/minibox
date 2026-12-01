package domain

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"minibox/pkg/apperr"
)

// lampType là nhóm mẫu: power-source (select, bắt buộc, tạo biến thể nếu variant), wattage (number), rooms (multi_select).
func lampType(t *testing.T, variant bool) *ProductType {
	t.Helper()
	sequence := 0
	newID := func() string { sequence++; return fmt.Sprintf("id-%d", sequence) }
	values := func(codes ...string) []AttributeValueSpec {
		var specs []AttributeValueSpec
		for _, code := range codes {
			specs = append(specs, AttributeValueSpec{Code: code, Labels: []Label{{Locale: "vi", Label: code}}})
		}
		return specs
	}
	label := []Label{{Locale: "vi", Label: "x"}}
	productType, err := NewProductType("type-1", "lamp", 0, label, []AttributeSpec{
		{Code: "power-source", DataType: AttributeSelect, Required: true, Variant: variant, Labels: label, Values: values("usb", "battery")},
		{Code: "wattage", DataType: AttributeNumber, Labels: label},
		{Code: "rooms", DataType: AttributeMultiSelect, Labels: label, Values: values("bed", "desk")},
	}, newID)
	if err != nil {
		t.Fatal(err)
	}
	return productType
}

func productText(slug string) ProductText {
	return ProductText{Locale: "vi", Name: " Đèn ngủ ", Slug: slug, SeoTitle: "  "}
}

func newProduct(t *testing.T, productType *ProductType, values ...AttributeValueInput) *Product {
	t.Helper()
	product, err := NewProduct("product-1", productType, "category-1", []ProductText{productText("den-ngu")}, values, now)
	if err != nil {
		t.Fatal(err)
	}
	return product
}

func size(value int32) *int32 { return &value }

func variantData() VariantData {
	return VariantData{TrackingMode: TrackingSKU, SupplyMethod: SupplyStockOnly, WeightGrams: size(250), Images: []string{" a.webp ", "a.webp"}}
}

func TestProductNhapChuanHoaGiaTriThuocTinhTheoKieu(t *testing.T) {
	product := newProduct(t, lampType(t, false),
		AttributeValueInput{Code: "power-source", Values: []string{"usb"}},
		AttributeValueInput{Code: "wattage", Values: []string{"+05.50"}},
		AttributeValueInput{Code: "rooms", Values: []string{"desk", "bed", "desk"}})
	if product.Status() != ProductStatusDraft || product.Translations()[0].Name != "Đèn ngủ" || product.Translations()[0].SeoTitle != "" {
		t.Fatalf("sản phẩm: %+v", product)
	}
	var values []string
	for _, value := range product.AttributeValues() {
		values = append(values, value.Value)
	}
	if !slices.Equal(values, []string{"usb", "5.5", "desk", "bed"}) {
		t.Fatalf("giá trị chuẩn hoá: %v", values)
	}
	if events := product.PullEvents(); len(events) != 1 || events[0].Action != "ProductCreated" {
		t.Fatalf("events: %+v", events)
	}
}

func TestProductTuChoiGiaTriVaBanDichSai(t *testing.T) {
	type testCase struct {
		name   string
		texts  []ProductText
		values []AttributeValueInput
		want   error
	}
	productType := lampType(t, true)
	for _, testCase := range []testCase{
		{"thiếu vi", []ProductText{{Locale: "en", Name: "Lamp", Slug: "lamp"}}, nil, ErrProductDefaultTranslationMissing},
		{"slug sai", []ProductText{{Locale: "vi", Name: "Đèn", Slug: "Den Ngu"}}, nil, ErrProductTranslationInvalid},
		{"SEO quá dài", []ProductText{{Locale: "vi", Name: "Đèn", Slug: "den", SeoTitle: string(make([]rune, 201))}}, nil, ErrProductTranslationInvalid},
		{"number sai", nil, []AttributeValueInput{{Code: "wattage", Values: []string{"1e3"}}}, ErrProductAttributeValueInvalid},
		{"select ngoài danh sách", nil, []AttributeValueInput{{Code: "rooms", Values: []string{"kitchen"}}}, ErrProductAttributeValueInvalid},
		{"thuộc tính tạo biến thể", nil, []AttributeValueInput{{Code: "power-source", Values: []string{"usb"}}}, ErrProductAttributeValueInvalid},
		{"ngoài nhóm", nil, []AttributeValueInput{{Code: "color", Values: []string{"red"}}}, ErrProductAttributeValueInvalid},
		{"lặp thuộc tính", nil, []AttributeValueInput{{Code: "wattage", Values: []string{"1"}}, {Code: "wattage", Values: []string{"2"}}}, ErrProductAttributeValueInvalid},
		{"text rỗng", nil, []AttributeValueInput{{Code: "rooms", Values: []string{}}}, ErrProductAttributeValueInvalid},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			texts := testCase.texts
			if texts == nil {
				texts = []ProductText{productText("den")}
			}
			if _, err := NewProduct("p", productType, "c", texts, testCase.values, now); !errors.Is(err, testCase.want) {
				t.Fatalf("lỗi %v, muốn %v", err, testCase.want)
			}
		})
	}
}

func TestNormalizeNumber(t *testing.T) {
	for input, want := range map[string]string{"5.50": "5.5", "-0.0": "0", ".5": "0.5", "5.": "5", "007": "7", "-1.250": "-1.25"} {
		if got, ok := normalizeNumber(input); !ok || got != want {
			t.Errorf("%q → %q %v, muốn %q", input, got, ok, want)
		}
	}
	for _, input := range []string{"", "abc", "1e3", "1,5", "--1", "."} {
		if _, ok := normalizeNumber(input); ok {
			t.Errorf("%q phải sai", input)
		}
	}
}

func TestProductUpdateDoiSlugLuuLichSuVaKhoaNhomKhiCoBienThe(t *testing.T) {
	productType := lampType(t, true)
	product := newProduct(t, productType)
	if err := product.Update(productType, "category-2", []ProductText{productText("den-moi")}, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := redirects(product.SlugHistory()); !slices.Equal(got, []string{"vi:den-ngu"}) || product.CategoryID() != "category-2" {
		t.Fatalf("lịch sử slug %v, danh mục %s", got, product.CategoryID())
	}
	if err := product.Update(productType, "category-2", []ProductText{productText("den-ngu")}, nil, now); err != nil || len(product.SlugHistory()) != 1 ||
		product.SlugHistory()[0].Slug != "den-moi" {
		t.Fatalf("lấy lại slug cũ: %v %v", err, product.SlugHistory())
	}
	if _, err := product.AddVariant(productType, "v1", "usb-1", []VariantOption{{Code: "power-source", Value: "usb"}}, variantData()); err != nil {
		t.Fatal(err)
	}
	other := RestoreProductType("type-2", "pot", 0, nil, 0, nil, nil, false, nil)
	if err := product.Update(other, "category-2", []ProductText{productText("den-ngu")}, nil, now); !errors.Is(err, ErrProductTypeLocked) {
		t.Fatalf("đổi nhóm khi có biến thể: %v", err)
	}
}

func Test_ac237_1_SKUTrungTrongSanPhamVaSaiDangBiTuChoi(t *testing.T) {
	productType := lampType(t, true)
	product := newProduct(t, productType)
	variant, err := product.AddVariant(productType, "v1", " lamp-usb ", []VariantOption{{Code: "power-source", Value: "usb"}}, variantData())
	if err != nil || variant.SKU != "LAMP-USB" || !slices.Equal(variant.Data.Images, []string{"a.webp"}) {
		t.Fatalf("thêm: %+v %v", variant, err)
	}
	if _, err := product.AddVariant(productType, "v2", "LAMP-usb", []VariantOption{{Code: "power-source", Value: "battery"}}, variantData()); !errors.Is(err, ErrSKUTaken) {
		t.Fatalf("SKU trùng: %v", err)
	}
	if _, err := product.AddVariant(productType, "v2", "LAMP USB", []VariantOption{{Code: "power-source", Value: "battery"}}, variantData()); !errors.Is(err, ErrSKUInvalid) {
		t.Fatalf("SKU sai dạng: %v", err)
	}
}

func Test_ac237_2_ChiToHopDuocChonThanhBienThe(t *testing.T) {
	productType := lampType(t, true)
	product := newProduct(t, productType)
	usb := []VariantOption{{Code: "power-source", Value: "usb"}}
	if _, err := product.AddVariant(productType, "v1", "A", usb, variantData()); err != nil {
		t.Fatal(err)
	}
	type testCase struct {
		name    string
		options []VariantOption
		want    error
	}
	for _, testCase := range []testCase{
		{"tổ hợp lặp", usb, ErrVariantCombinationTaken},
		{"thiếu thuộc tính", nil, ErrVariantOptionsInvalid},
		{"ngoài danh sách", []VariantOption{{Code: "power-source", Value: "solar"}}, ErrVariantOptionsInvalid},
		{"thuộc tính mô tả", []VariantOption{{Code: "rooms", Value: "bed"}}, ErrVariantOptionsInvalid},
	} {
		if _, err := product.AddVariant(productType, "v2", "B", testCase.options, variantData()); !errors.Is(err, testCase.want) {
			t.Errorf("%s: %v", testCase.name, err)
		}
	}
	if len(product.Variants()) != 1 {
		t.Fatalf("số biến thể: %d", len(product.Variants()))
	}
	plain := lampType(t, false)
	single := newProduct(t, plain, AttributeValueInput{Code: "power-source", Values: []string{"usb"}})
	if _, err := single.AddVariant(plain, "v1", "ONLY", nil, variantData()); err != nil {
		t.Fatalf("nhóm không có thuộc tính tạo biến thể: %v", err)
	}
}

func Test_ac237_4_ac238_1_DuLieuBienTheKiemCheDoTheoDoiPhuongThucCungCapKichThuoc(t *testing.T) {
	productType := lampType(t, false)
	product := newProduct(t, productType)
	if _, err := product.AddVariant(productType, "v1", "A", nil, variantData()); err != nil {
		t.Fatal(err)
	}
	type testCase struct {
		name   string
		mutate func(*VariantData)
	}
	for _, testCase := range []testCase{
		{"chế độ lạ", func(data *VariantData) { data.TrackingMode = "batch" }},
		{"thiếu phương thức cung cấp", func(data *VariantData) { data.SupplyMethod = "" }},
		{"phương thức lạ", func(data *VariantData) { data.SupplyMethod = "preorder" }},
		{"khối lượng 0", func(data *VariantData) { data.WeightGrams = size(0) }},
		{"ảnh rỗng", func(data *VariantData) { data.Images = []string{" "} }},
		{"quá 20 ảnh", func(data *VariantData) { data.Images = make([]string, 21) }},
	} {
		data := variantData()
		testCase.mutate(&data)
		if err := product.UpdateVariant("v1", data); !errors.Is(err, ErrVariantDataInvalid) {
			t.Errorf("%s: %v", testCase.name, err)
		}
	}
	data := variantData()
	data.TrackingMode, data.SupplyMethod = TrackingSerial, SupplyMadeToOrder
	if err := product.UpdateVariant("v1", data); err != nil || product.Variants()[0].Data.TrackingMode != TrackingSerial ||
		product.Variants()[0].Data.SupplyMethod != SupplyMadeToOrder {
		t.Fatalf("sửa: %v %+v", err, product.Variants()[0])
	}
	if err := product.UpdateVariant("khong-co", data); !errors.Is(err, ErrVariantNotFound) {
		t.Fatalf("biến thể không có: %v", err)
	}
}

func Test_ac237_3_VoHieuBienTheIdempotent(t *testing.T) {
	productType := lampType(t, false)
	product := newProduct(t, productType)
	if _, err := product.AddVariant(productType, "v1", "A", nil, variantData()); err != nil {
		t.Fatal(err)
	}
	product.PullEvents()
	for range 2 {
		if err := product.SetVariantActive("v1", false); err != nil {
			t.Fatal(err)
		}
	}
	if events := product.PullEvents(); len(events) != 1 || events[0].Payload.(VariantPayload).Active || product.Variants()[0].Active {
		t.Fatalf("vô hiệu: %+v", events)
	}
}

func Test_ac241_1_ac241_2_GiaVaChiPhiTheoBienThe(t *testing.T) {
	productType := lampType(t, false)
	product := newProduct(t, productType)
	if _, err := product.AddVariant(productType, "v1", "A", nil, variantData()); err != nil {
		t.Fatal(err)
	}
	for _, price := range []int64{150_000, 150_000, 3_000_000_000} {
		if _, err := product.SetVariantPrice("v1", price, "staff-1", now); err != nil {
			t.Fatal(err)
		}
	}
	if changes := product.PriceChanges(); len(changes) != 2 || *product.Variants()[0].Price != 3_000_000_000 {
		t.Fatalf("lịch sử giá: %+v", changes)
	}
	for _, price := range []int64{0, MaxPrice + 1} {
		if _, err := product.SetVariantPrice("v1", price, "staff-1", now); !errors.Is(err, ErrPriceInvalid) {
			t.Errorf("giá %d: %v", price, err)
		}
	}
	if _, err := product.SetVariantPrice("x", 1, "staff-1", now); !errors.Is(err, ErrVariantNotFound) {
		t.Fatalf("biến thể không có: %v", err)
	}
	cost := CostEstimate{Material: 90_000, Machine: 20_000, Labor: 15_000, Parts: 5_000, PostProcessing: 4_000, Waste: 3_000, Packaging: 2_000}
	if changed, err := product.SetVariantCost("v1", cost); err != nil || !changed || product.Variants()[0].Cost.Total() != 139_000 {
		t.Fatalf("chi phí: %v %v", changed, err)
	}
	if changed, _ := product.SetVariantCost("v1", cost); changed {
		t.Fatal("cùng chi phí không được tính là đổi")
	}
	if _, err := product.SetVariantCost("v1", CostEstimate{Material: -1}); !errors.Is(err, ErrCostInvalid) {
		t.Fatalf("chi phí âm: %v", err)
	}
	if len(product.PriceChanges()) != 2 || *product.Variants()[0].Price != 3_000_000_000 {
		t.Fatal("đổi chi phí không được đụng giá")
	}
}

func Test_ac239_1_LuongTrangThaiGhiLichSuVaTachNguoiDuyet(t *testing.T) {
	product := newProduct(t, lampType(t, false))
	steps := []struct{ action, actor, reason, want string }{
		{ActionSubmit, "a", "", ProductStatusInReview},
		{ActionReject, "b", "Thiếu ảnh", ProductStatusRejected},
		{ActionSubmit, "a", "", ProductStatusInReview},
		{ActionApprove, "b", "", ProductStatusPublished},
		{ActionPause, "b", "Hết hàng", ProductStatusPaused},
		{ActionResume, "b", "", ProductStatusPublished},
		{ActionArchive, "b", "", ProductStatusArchived},
	}
	for _, step := range steps {
		if err := product.Transition(step.action, step.actor, step.reason, now); err != nil || product.Status() != step.want {
			t.Fatalf("%s: %v → %s", step.action, err, product.Status())
		}
	}
	if changes := product.StatusChanges(); len(changes) != len(steps) || changes[1].Reason != "Thiếu ảnh" || changes[1].Actor != "b" {
		t.Fatalf("lịch sử: %+v", changes)
	}
	if err := product.Transition(ActionResume, "b", "", now); !errors.Is(err, ErrProductTransitionInvalid) || len(product.StatusChanges()) != len(steps) {
		t.Fatalf("sai luồng: %v", err)
	}

	other := newProduct(t, lampType(t, false))
	if err := other.Transition(ActionApprove, "b", "", now); !errors.Is(err, ErrProductTransitionInvalid) {
		t.Fatalf("duyệt nháp: %v", err)
	}
	_ = other.Transition(ActionSubmit, "a", "", now)
	if err := other.Transition(ActionApprove, "a", "", now); !errors.Is(err, ErrSameActor) {
		t.Fatalf("tự duyệt: %v", err)
	}
	if err := other.Transition(ActionReject, "b", " ", now); !errors.Is(err, ErrReasonRequired) || other.Status() != ProductStatusInReview {
		t.Fatalf("từ chối thiếu lý do: %v", err)
	}
	restored := RestoreProduct(ProductState{ID: "p", Status: ProductStatusInReview, Submitter: "a"})
	if err := restored.Transition(ActionReject, "a", "x", now); !errors.Is(err, ErrSameActor) {
		t.Fatalf("người gửi đã lưu tự từ chối: %v", err)
	}
}

func Test_ac239_2_ac240_1_SubmissionGapsLietKeMaThieu(t *testing.T) {
	productType := lampType(t, false)
	product := newProduct(t, productType)
	if gaps := product.SubmissionGaps(productType, false); !slices.Equal(gaps, []string{"variant_missing", "media_missing", "attribute_missing:power-source"}) {
		t.Fatalf("trống: %v", gaps)
	}
	_, _ = product.AddVariant(productType, "v1", "A", nil, variantData())
	_, _ = product.AddVariant(productType, "v2", "B", nil, variantData())
	_ = product.SetVariantActive("v2", false)
	if gaps := product.SubmissionGaps(productType, true); !slices.Equal(gaps, []string{"price_missing:A", "attribute_missing:power-source"}) {
		t.Fatalf("thiếu giá: %v", gaps)
	}
	_, _ = product.SetVariantPrice("v1", 100, "a", now)
	_ = product.Update(productType, "c", []ProductText{productText("den-ngu")}, []AttributeValueInput{{Code: "power-source", Values: []string{"usb"}}}, now)
	if gaps := product.SubmissionGaps(productType, true); len(gaps) != 0 {
		t.Fatalf("đủ: %v", gaps)
	}
	if err := productType.SetSafety(true, nil); err != nil {
		t.Fatal(err)
	}
	if gaps := product.SubmissionGaps(productType, true); !slices.Equal(gaps, []string{"safety_info_missing"}) {
		t.Fatalf("thiếu an toàn: %v", gaps)
	}
	if err := product.SetSafety([]LocalizedText{{Locale: "vi", Text: "Chỉ dùng nguồn 5V"}}, nil); err != nil || product.MissingSafetyInfo(productType) {
		t.Fatalf("bổ sung an toàn: %v", err)
	}
	var appError *apperr.Error
	if err := SubmissionIncomplete([]string{"variant_missing"}); !errors.As(err, &appError) || appError.Code != "Product.SubmissionIncomplete" ||
		!slices.Equal(appError.Details, []string{"variant_missing"}) {
		t.Fatalf("SubmissionIncomplete: %v", err)
	}
}

func Test_ac240_2_TuyenBoAnToanCanTepCanCuVaNoiDungHopLe(t *testing.T) {
	product := newProduct(t, lampType(t, false))
	statements := []LocalizedText{{Locale: "vi", Text: "An toàn cho cá"}}
	type testCase struct {
		name   string
		usage  []LocalizedText
		claims []SafetyClaim
		want   error
	}
	for _, testCase := range []testCase{
		{"thiếu tệp căn cứ", nil, []SafetyClaim{{Kind: ClaimAquaticSafety, Statements: statements}}, ErrClaimEvidenceMissing},
		{"loại lạ", nil, []SafetyClaim{{Kind: "toy", EvidenceUploadID: "u", Statements: statements}}, ErrClaimInvalid},
		{"nội dung thiếu vi", nil, []SafetyClaim{{Kind: ClaimMaterial, EvidenceUploadID: "u", Statements: []LocalizedText{{Locale: "en", Text: "x"}}}}, ErrClaimInvalid},
		{"nội dung rỗng", nil, []SafetyClaim{{Kind: ClaimMaterial, EvidenceUploadID: "u"}}, ErrClaimInvalid},
		{"sử dụng thiếu vi", []LocalizedText{{Locale: "en", Text: "Use 5V"}}, nil, ErrUsageInvalid},
		{"sử dụng locale lặp", []LocalizedText{{Locale: "vi", Text: "a"}, {Locale: "vi", Text: "b"}}, nil, ErrUsageInvalid},
	} {
		if err := product.SetSafety(testCase.usage, testCase.claims); !errors.Is(err, testCase.want) {
			t.Errorf("%s: %v", testCase.name, err)
		}
	}
	claims := []SafetyClaim{{Kind: ClaimAquaticSafety, EvidenceUploadID: "u", Statements: statements}, {Kind: ClaimMaterial, EvidenceUploadID: "u", Statements: statements}}
	if err := product.SetSafety(nil, claims); err != nil || len(product.Claims()) != 2 {
		t.Fatalf("lưu tuyên bố: %v", err)
	}
}

func Test_ac239_4_BanSuaChiApKhiNguoiKhacDuyet(t *testing.T) {
	productType := lampType(t, false)
	product := newProduct(t, productType)
	_, _ = product.AddVariant(productType, "v1", "A", nil, variantData())
	_, _ = product.SetVariantPrice("v1", 100_000, "a", now)
	revision := NewProductRevision("r1", product.ID(), "a")
	if err := revision.StagePrice(product, "v1", 250_000); err != nil || *product.Variants()[0].Price != 100_000 {
		t.Fatalf("ghi giá vào bản sửa: %v", err)
	}
	if err := revision.StagePrice(product, "x", 1); !errors.Is(err, ErrVariantNotFound) {
		t.Fatalf("biến thể không có: %v", err)
	}
	if err := revision.StageSafety([]LocalizedText{{Locale: "en", Text: "x"}}, nil); !errors.Is(err, ErrUsageInvalid) {
		t.Fatalf("an toàn sai: %v", err)
	}
	if err := revision.StageSafety([]LocalizedText{{Locale: "vi", Text: "Chỉ dùng nguồn 5V"}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := revision.Approve(product, "b", now); !errors.Is(err, ErrRevisionTransitionInvalid) {
		t.Fatalf("duyệt khi chưa gửi: %v", err)
	}
	if err := revision.Submit("a"); err != nil {
		t.Fatal(err)
	}
	if err := revision.StagePrice(product, "v1", 300_000); !errors.Is(err, ErrRevisionLocked) {
		t.Fatalf("sửa khi chờ duyệt: %v", err)
	}
	if err := revision.Approve(product, "a", now); !errors.Is(err, ErrSameActor) {
		t.Fatalf("tự duyệt: %v", err)
	}
	if err := revision.Reject("b", ""); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("từ chối thiếu lý do: %v", err)
	}
	if err := revision.Reject("b", "Giá thấp"); err != nil || revision.Status() != RevisionStatusRejected {
		t.Fatalf("từ chối: %v", err)
	}
	_ = revision.Submit("a")
	if err := revision.Approve(product, "b", now); err != nil || revision.Status() != RevisionStatusApplied {
		t.Fatalf("duyệt: %v", err)
	}
	if *product.Variants()[0].Price != 250_000 || len(product.Usage()) != 1 || product.PriceChanges()[1].ChangedBy != "a" {
		t.Fatalf("áp vào sản phẩm: %+v %+v", product.Variants()[0], product.PriceChanges())
	}
	empty := NewProductRevision("r2", product.ID(), "a")
	if err := empty.Submit("a"); !errors.Is(err, ErrRevisionTransitionInvalid) {
		t.Fatalf("gửi bản sửa rỗng: %v", err)
	}
}

func Test_ac238_2_ac238_3_TachSoLuongVaNhanTheoPhuongThuc(t *testing.T) {
	type testCase struct {
		method              string
		quantity, available int32
		want                SupplySplit
		labels              []string
	}
	for _, testCase := range []testCase{
		{SupplyStockThenMake, 5, 0, SupplySplit{ToMake: 5}, []string{LabelMadeToOrder}},
		{SupplyStockThenMake, 5, 3, SupplySplit{FromStock: 3, ToMake: 2}, []string{LabelInStock, LabelMadeToOrder}},
		{SupplyStockOnly, 3, 2, SupplySplit{FromStock: 2, Unavailable: 1}, []string{LabelInStock}},
		{SupplyStockOnly, 1, -4, SupplySplit{Unavailable: 1}, []string{LabelOutOfStock}},
		{SupplyMadeToOrder, 4, 9, SupplySplit{ToMake: 4}, []string{LabelMadeToOrder}},
	} {
		if got := SplitSupply(testCase.method, testCase.quantity, testCase.available); got != testCase.want {
			t.Errorf("%s %d/%d: %+v", testCase.method, testCase.quantity, testCase.available, got)
		}
		if got := SupplyLabels(testCase.method, testCase.available); !slices.Equal(got, testCase.labels) {
			t.Errorf("%s nhãn: %v", testCase.method, got)
		}
	}
}

func Test_ac239_5_NhomCanAnToanThieuThongTinVaHanhDongSaiLuong(t *testing.T) {
	productType := lampType(t, false)
	if err := productType.SetSafety(true, nil); err != nil {
		t.Fatal(err)
	}
	product := newProduct(t, productType)
	if gaps := product.SubmissionGaps(productType, true); !slices.Contains(gaps, "safety_info_missing") {
		t.Fatalf("thiếu mã safety_info_missing: %v", gaps)
	}
	if !product.Allows(ActionSubmit) || product.Allows(ActionApprove) {
		t.Fatal("nháp chỉ được gửi duyệt, không được duyệt")
	}
}
