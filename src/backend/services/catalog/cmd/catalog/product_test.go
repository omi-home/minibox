package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"minibox/internal/pgtest"
	"minibox/services/catalog/internal/app"
)

const (
	editor   = app.PermissionProductManage
	pricer   = app.PermissionPriceWrite
	approver = app.PermissionProductManage + "," + app.PermissionProductApprove
	// submitter gửi duyệt (staff-1) và có cả quyền duyệt để thử tự duyệt.
	submitter = app.PermissionProductManage + "," + app.PermissionProductSubmit + "," + app.PermissionProductApprove
	// reviewer là người duyệt khác người gửi.
	reviewer = "staff-2"
)

type productDetail struct {
	ID            string `json:"id"`
	ProductTypeID string `json:"productTypeId"`
	CategoryID    string `json:"categoryId"`
	Status        string `json:"status"`
	Version       int64  `json:"version"`
	Translations  []struct {
		Locale   string  `json:"locale"`
		Slug     string  `json:"slug"`
		SeoTitle *string `json:"seoTitle"`
	} `json:"translations"`
	Attributes []struct {
		Code   string   `json:"code"`
		Values []string `json:"values"`
	} `json:"attributes"`
	TaxonIDs []string `json:"taxonIds"`
	Variants []struct {
		ID      string `json:"id"`
		SKU     string `json:"sku"`
		Active  bool   `json:"active"`
		Price   *int64 `json:"price"`
		Options []struct {
			Code  string `json:"code"`
			Value string `json:"value"`
		} `json:"options"`
		Data struct {
			TrackingMode string   `json:"trackingMode"`
			SupplyMethod string   `json:"supplyMethod"`
			WeightGrams  *int32   `json:"weightGrams"`
			HeightMm     *int32   `json:"heightMm"`
			Images       []string `json:"images"`
		} `json:"data"`
	} `json:"variants"`
}

func (client apiClient) product(id string) productDetail {
	client.t.Helper()
	var detail productDetail
	client.get("/admin/products/"+id, editor, &detail)
	return detail
}

func (client apiClient) exec(sql string) {
	client.t.Helper()
	pgtest.Exec(client.t, client.migrator, sql)
}

func productBody(productTypeID, categoryID, slug string, attributes []any, version ...int64) map[string]any {
	if attributes == nil {
		attributes = []any{map[string]any{"code": "power-source", "values": []string{"usb"}}, map[string]any{"code": "wattage", "values": []string{"5.50"}}}
	}
	body := map[string]any{"productTypeId": productTypeID, "categoryId": categoryID, "attributes": attributes,
		"translations": []any{
			map[string]any{"locale": "vi", "name": "Đèn ngủ", "slug": slug, "seoTitle": "Đèn ngủ gốm"},
			map[string]any{"locale": "en", "name": "Night lamp", "description": "EN", "slug": slug + "-en"},
		}}
	if len(version) > 0 {
		body["version"] = version[0]
	}
	return body
}

// newProduct tạo sản phẩm nháp slug trong nhóm productTypeID (rỗng = nhóm mới không có thuộc tính tạo biến thể).
func (client apiClient) newProduct(slug, productTypeID string) string {
	client.t.Helper()
	if productTypeID == "" {
		productTypeID = client.create("/admin/product-types", attributeManager, lamp(slug+"-type", false))
	}
	return client.create("/admin/products", editor, productBody(productTypeID, client.createCategory(slug+"-cat", ""), slug, nil))
}

// variantProduct tạo sản phẩm trong nhóm có power-source là thuộc tính tạo biến thể.
func (client apiClient) variantProduct(prefix string) string {
	client.t.Helper()
	productTypeID := client.create("/admin/product-types", attributeManager, lamp(prefix+"-type", true))
	return client.create("/admin/products", editor, productBody(productTypeID, client.createCategory(prefix+"-cat", ""), prefix,
		[]any{map[string]any{"code": "wattage", "values": []string{"5"}}}))
}

func variantData(trackingMode string, supplyMethod any) map[string]any {
	data := map[string]any{"trackingMode": trackingMode, "weightGrams": 250, "lengthMm": 100, "widthMm": 100, "heightMm": 200, "images": []string{"lamp/1.webp"}}
	if supplyMethod != nil {
		data["supplyMethod"] = supplyMethod
	}
	return data
}

// addVariant thêm biến thể với tổ hợp power-source = power (rỗng = tổ hợp rỗng), chế độ sku, cung cấp stock_only.
func (client apiClient) addVariant(product, sku, power string, permissions string, data map[string]any) (int, string) {
	client.t.Helper()
	options := []any{}
	if power != "" {
		options = append(options, map[string]string{"code": "power-source", "value": power})
	}
	if data == nil {
		data = variantData("sku", "stock_only")
	}
	status, content := client.send(http.MethodPost, "/admin/products/"+product+"/variants", permissions,
		map[string]any{"sku": sku, "options": options, "data": data, "version": client.product(product).Version})
	var id string
	_ = json.Unmarshal(content, &id)
	return status, id
}

func (client apiClient) mustAddVariant(product, sku, power string, data map[string]any) string {
	client.t.Helper()
	status, id := client.addVariant(product, sku, power, editor, data)
	if status != http.StatusOK {
		client.t.Fatalf("thêm biến thể %s: %d", sku, status)
	}
	return id
}

func (client apiClient) setPrice(product, variant string, price int64, permissions string) int {
	client.t.Helper()
	return client.status(http.MethodPut, fmt.Sprintf("/admin/products/%s/variants/%s/price", product, variant), permissions,
		map[string]any{"price": price, "version": client.product(product).Version})
}

func (client apiClient) setActive(product, variant string, active bool) int {
	client.t.Helper()
	return client.status(http.MethodPut, fmt.Sprintf("/admin/products/%s/variants/%s/active", product, variant), editor,
		map[string]any{"active": active, "version": client.product(product).Version})
}

// publish đặt thẳng trạng thái published (luồng duyệt có test riêng).
func (client apiClient) publish(product string) {
	client.exec(fmt.Sprintf("UPDATE product SET status = 'published' WHERE id = '%s'", product))
}

// ready bổ sung biến thể (tổ hợp rỗng) + giá + một ảnh công khai (alt vi "Ảnh") để sản phẩm qua kiểm gửi duyệt. Bộ ảnh thuộc phần media (#623)
// nên chèn thẳng DB.
func (client apiClient) ready(product, sku string) string {
	client.t.Helper()
	variant := client.mustAddVariant(product, sku, "", nil)
	if status := client.setPrice(product, variant, 100_000, pricer); status != http.StatusNoContent {
		client.t.Fatalf("đặt giá: %d", status)
	}
	mediaRow := uuid.NewString()
	client.exec(fmt.Sprintf(`INSERT INTO product_gallery (product_id) VALUES ('%[1]s');
		INSERT INTO product_media (id, product_id, media_id, position) VALUES ('%[2]s', '%[1]s', '%[3]s', 0);
		INSERT INTO product_media_alt (media_row_id, locale, text) VALUES ('%[2]s', 'vi', 'Ảnh')`, product, mediaRow, uuid.NewString()))
	return variant
}

func (client apiClient) submit(product, permissions string) int {
	client.t.Helper()
	return client.status(http.MethodPost, "/admin/products/"+product+"/submit", permissions, map[string]any{"version": client.product(product).Version})
}

func (client apiClient) review(product, action string, reason any, permissions string) int {
	client.t.Helper()
	return client.status(http.MethodPost, "/admin/products/"+product+"/review", permissions,
		map[string]any{"action": action, "reason": reason, "version": client.product(product).Version})
}

func (client apiClient) setSafety(product string, usage, claims []any) int {
	client.t.Helper()
	return client.status(http.MethodPut, "/admin/products/"+product+"/safety", editor,
		map[string]any{"usage": usage, "claims": claims, "version": client.product(product).Version})
}

// upload chèn upload ở trạng thái status (luồng quarantine thuộc #623).
func (client apiClient) upload(purpose, status string) string {
	client.t.Helper()
	id := uuid.NewString()
	kind, sha256, reason := "stl", "NULL", "NULL"
	if purpose == "evidence" {
		kind = "pdf"
	}
	if status == "ready" {
		sha256 = "'" + strings.Repeat("a", 64) + "'"
	}
	if status == "rejected" {
		reason = "'infected'"
	}
	client.exec(fmt.Sprintf(`INSERT INTO file_upload (id, purpose, file_name, content_type, kind, declared_size, status, reject_reason, sha256, created_by, created_at, updated_at)
		VALUES ('%s', '%s', 'f', 'x', '%s', 10, '%s', %s, %s, 'staff-1', now(), now())`, id, purpose, kind, status, reason, sha256))
	return id
}

func text(locale, value string) map[string]string { return map[string]string{"locale": locale, "text": value} }

func claim(evidence, kind string) map[string]any {
	return map[string]any{"kind": kind, "evidenceUploadId": evidence, "statements": []any{text("vi", "An toàn cho cá"), text("en", "Fish safe")}}
}

// Sản phẩm và biến thể (phần 2, #622) đi trọn đường trên DB đã migrate với role thật; port từ ApiHostTests của bản .NET
// (phần phát catalog.VariantChanged.v1 của ac237_3 nằm ở storefront_test.go cùng outbox, #624).
func TestSanPhamVaBienThe(t *testing.T) {
	server, migratorConnectionString := startCatalog(t)
	newClient := func(t *testing.T) apiClient { return apiClient{t: t, server: server, migrator: migratorConnectionString} }

	t.Run("ac236_2 một sản phẩm thuộc nhiều bộ sưu tập và nhiều thẻ; đổi bộ sưu tập không đụng thẻ; danh mục độc lập", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("t2-sp", "")
		first := client.create("/admin/collections", curator, map[string]any{"sortOrder": 0, "translations": texts("t2-qua-tang")})
		second := client.create("/admin/collections", curator, map[string]any{"sortOrder": 0, "translations": texts("t2-ban-chay")})
		tagA := client.create("/admin/tags", curator, map[string]any{"sortOrder": 0, "translations": texts("t2-de-cham")})
		tagB := client.create("/admin/tags", curator, map[string]any{"sortOrder": 0, "translations": texts("t2-trong-nha")})
		category := client.createCategory("t2-den", "")
		setTaxa := func(product, path string, ids ...string) int {
			if ids == nil {
				ids = []string{}
			}
			return client.status(http.MethodPut, "/admin/products/"+product+"/"+path, curator, map[string]any{"ids": ids})
		}
		count := func(extra string) int64 {
			return client.count(fmt.Sprintf("SELECT count(*) FROM product_taxon WHERE product_id = '%s'%s", product, extra))
		}
		if setTaxa(product, "collections", first, second) != http.StatusNoContent || setTaxa(product, "tags", tagA, tagB, tagB) != http.StatusNoContent || count("") != 4 {
			t.Fatalf("gắn 4 taxon: %d", count(""))
		}
		if setTaxa(product, "collections", second) != http.StatusNoContent || count("") != 3 || count(fmt.Sprintf(" AND taxon_id = '%s'", second)) != 1 {
			t.Fatalf("đổi bộ sưu tập: %d", count(""))
		}
		if status := setTaxa(product, "collections", tagA); status != http.StatusNotFound {
			t.Fatalf("thẻ vào chỗ bộ sưu tập: %d", status)
		}
		if status := setTaxa(product, "collections", category); status != http.StatusNotFound {
			t.Fatalf("id danh mục: %d", status)
		}
		if status := client.status(http.MethodDelete, fmt.Sprintf("/admin/collections/%s?version=%d", first, client.taxonVersion("collections", first)), curator, nil); status != http.StatusNoContent {
			t.Fatalf("xóa bộ sưu tập: %d", status)
		}
		if status := setTaxa(product, "collections", first, second); status != http.StatusNotFound || count("") != 3 {
			t.Fatalf("gắn taxon đã xóa: %d", status)
		}
		if setTaxa(product, "tags") != http.StatusNoContent || count("") != 1 {
			t.Fatalf("bỏ hết thẻ: %d", count(""))
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM audit_log WHERE action = 'ProductTaxaChanged' AND aggregate_id = '%s'", product)); got != 4 {
			t.Fatalf("audit ProductTaxaChanged = %d", got)
		}
		if status := setTaxa(uuid.NewString(), "tags", tagA); status != http.StatusNotFound {
			t.Fatalf("sản phẩm không có: %d", status)
		}
		if status := client.status(http.MethodPut, "/admin/products/"+product+"/tags", editor, map[string]any{"ids": []string{}}); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền collection: %d", status)
		}
	})

	t.Run("sản phẩm nháp: bản dịch/SEO và giá trị chuẩn hoá; slug trùng 409; giá trị sai 400; nhóm/danh mục không có 404; sửa đổi slug lưu lịch sử, sai version 409", func(t *testing.T) {
		client := newClient(t)
		productType := client.create("/admin/product-types", attributeManager, lamp("s1-lamp", false))
		category := client.createCategory("s1-cat", "")
		id := client.newProduct("s1-den", productType)
		detail := client.product(id)
		vi := slices.IndexFunc(detail.Translations, func(text struct {
			Locale   string  `json:"locale"`
			Slug     string  `json:"slug"`
			SeoTitle *string `json:"seoTitle"`
		}) bool {
			return text.Locale == "vi"
		})
		if detail.Status != "draft" || detail.ProductTypeID != productType || *detail.Translations[vi].SeoTitle != "Đèn ngủ gốm" || len(detail.Attributes) != 2 ||
			detail.Attributes[0].Code != "power-source" || detail.Attributes[0].Values[0] != "usb" || detail.Attributes[1].Values[0] != "5.5" {
			t.Fatalf("chi tiết: %+v", detail)
		}
		type testCase struct {
			name string
			body map[string]any
			want int
		}
		for _, testCase := range []testCase{
			{"slug trùng", productBody(productType, category, "s1-den", nil), http.StatusConflict},
			{"giá trị ngoài danh sách", productBody(productType, category, "s1-x", []any{map[string]any{"code": "power-source", "values": []string{"solar"}}}), http.StatusBadRequest},
			{"nhóm không có", productBody(uuid.NewString(), category, "s1-y", nil), http.StatusNotFound},
			{"danh mục không có", productBody(productType, uuid.NewString(), "s1-z", nil), http.StatusNotFound},
		} {
			if status := client.status(http.MethodPost, "/admin/products", editor, testCase.body); status != testCase.want {
				t.Errorf("%s: %d", testCase.name, status)
			}
		}
		if status := client.status(http.MethodPut, "/admin/products/"+id, editor,
			productBody(productType, category, "s1-den-moi", []any{map[string]any{"code": "rooms", "values": []string{}}}, detail.Version)); status != http.StatusBadRequest {
			t.Fatalf("thuộc tính lạ: %d", status)
		}
		update := productBody(productType, category, "s1-den-moi", []any{map[string]any{"code": "wattage", "values": []string{"7"}}}, detail.Version)
		if status := client.status(http.MethodPut, "/admin/products/"+id, editor, update); status != http.StatusNoContent {
			t.Fatalf("sửa: %d", status)
		}
		if status := client.status(http.MethodPut, "/admin/products/"+id, editor, update); status != http.StatusConflict {
			t.Fatalf("sửa lại version cũ: %d", status)
		}
		if after := client.product(id); after.CategoryID != category || len(after.Attributes) != 1 || after.Attributes[0].Values[0] != "7" {
			t.Fatalf("sau sửa: %+v", after)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM product_slug_history WHERE product_id = '%s' AND locale = 'vi' AND slug = 's1-den'", id)); got != 1 {
			t.Fatalf("lịch sử slug = %d", got)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM audit_log WHERE action = 'ProductUpdated' AND aggregate_id = '%s'", id)); got != 1 {
			t.Fatalf("audit ProductUpdated = %d", got)
		}
		if status := client.status(http.MethodGet, "/admin/products/"+uuid.NewString(), editor, nil); status != http.StatusNotFound {
			t.Fatalf("sản phẩm không có: %d", status)
		}
	})

	t.Run("nhóm sản phẩm: không bỏ thuộc tính hoặc giá trị cho phép đang được sản phẩm dùng (409); bỏ cái chưa dùng được", func(t *testing.T) {
		client := newClient(t)
		productType := client.create("/admin/product-types", attributeManager, lamp("s2-lamp", false))
		client.newProduct("s2-den", productType)
		version := client.productType(productType).Version
		power := func(codes ...string) map[string]any {
			var values []any
			for _, code := range codes {
				values = append(values, map[string]any{"code": code, "labels": []any{label("vi", code)}})
			}
			return map[string]any{"code": "power-source", "dataType": "select", "required": true, "variant": false, "labels": []any{label("vi", "Nguồn")}, "values": values}
		}
		wattage := map[string]any{"code": "wattage", "dataType": "number", "unit": "W", "required": false, "variant": false, "labels": []any{label("vi", "W")}, "values": []any{}}
		update := func(attributes ...any) int {
			return client.status(http.MethodPut, "/admin/product-types/"+productType, attributeManager,
				map[string]any{"sortOrder": 0, "names": []any{label("vi", "Đèn")}, "attributes": attributes, "version": version})
		}
		if status := update(power("usb", "battery")); status != http.StatusConflict {
			t.Fatalf("bỏ wattage đang dùng: %d", status)
		}
		if status := update(power("battery"), wattage); status != http.StatusConflict {
			t.Fatalf("bỏ usb đang dùng: %d", status)
		}
		if status := update(power("usb"), wattage); status != http.StatusNoContent {
			t.Fatalf("bỏ battery chưa dùng: %d", status)
		}
	})

	t.Run("ac236_4 thiếu quyền catalog.product.manage 403 khi tạo/sửa/xem sản phẩm quản trị; 401 khi chưa đăng nhập", func(t *testing.T) {
		client := newClient(t)
		id := client.newProduct("s4-den", "")
		detail := client.product(id)
		body := productBody(detail.ProductTypeID, detail.CategoryID, "s4-x", nil, detail.Version)
		if status := client.status(http.MethodPost, "/admin/products", anonymous, body); status != http.StatusUnauthorized {
			t.Fatalf("ẩn danh: %d", status)
		}
		type testCase struct{ method, path string }
		for _, testCase := range []testCase{{http.MethodPost, "/admin/products"}, {http.MethodPut, "/admin/products/" + id}, {http.MethodGet, "/admin/products/" + id}} {
			if status := client.status(testCase.method, testCase.path, attributeManager, body); status != http.StatusForbidden {
				t.Errorf("%s %s: %d", testCase.method, testCase.path, status)
			}
		}
		if got := client.count("SELECT count(*) FROM product_translation WHERE slug = 's4-x'"); got != 0 {
			t.Fatalf("ghi lọt: %d", got)
		}
	})

	t.Run("ac237_1 SKU duy nhất toàn hệ thống — trùng ở sản phẩm khác (khác hoa thường) 409, sai dạng 400, không ghi thêm", func(t *testing.T) {
		client := newClient(t)
		first, second := client.variantProduct("v1-a"), client.variantProduct("v1-b")
		if status, _ := client.addVariant(first, "V1-LAMP-USB", "usb", editor, nil); status != http.StatusOK {
			t.Fatalf("thêm: %d", status)
		}
		if status, _ := client.addVariant(second, "v1-lamp-usb", "usb", editor, nil); status != http.StatusConflict {
			t.Fatalf("SKU trùng: %d", status)
		}
		if status, _ := client.addVariant(second, "V1 LAMP", "usb", editor, nil); status != http.StatusBadRequest {
			t.Fatalf("SKU sai dạng: %d", status)
		}
		if got := client.count("SELECT count(*) FROM product_variant WHERE sku LIKE 'V1%'"); got != 1 || client.product(first).Variants[0].SKU != "V1-LAMP-USB" {
			t.Fatalf("số biến thể V1 = %d", got)
		}
	})

	t.Run("ac237_2 chỉ tổ hợp được chọn thành biến thể; tổ hợp lặp 409, giá trị ngoài danh sách 400", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("v2")
		client.mustAddVariant(product, "V2-USB", "usb", nil)
		if variants := client.product(product).Variants; len(variants) != 1 || variants[0].Options[0].Code != "power-source" || variants[0].Options[0].Value != "usb" {
			t.Fatalf("biến thể: %+v", variants)
		}
		if status, _ := client.addVariant(product, "V2-USB-2", "usb", editor, nil); status != http.StatusConflict {
			t.Fatalf("tổ hợp lặp: %d", status)
		}
		if status, _ := client.addVariant(product, "V2-SOLAR", "solar", editor, nil); status != http.StatusBadRequest {
			t.Fatalf("giá trị ngoài danh sách: %d", status)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM product_variant WHERE product_id = '%s'", product)); got != 1 {
			t.Fatalf("số biến thể = %d", got)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM audit_log WHERE action = 'ProductVariantChanged' AND aggregate_id = '%s'", product)); got != 1 {
			t.Fatalf("audit ProductVariantChanged = %d", got)
		}
	})

	t.Run("ac237_3 vô hiệu biến thể lưu active=false; biến thể không có 404; kích hoạt lại được", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("v3")
		id := client.mustAddVariant(product, "V3-USB", "usb", nil)
		if status := client.setActive(product, id, false); status != http.StatusNoContent || client.product(product).Variants[0].Active {
			t.Fatalf("vô hiệu: %d", status)
		}
		if status := client.setActive(product, uuid.NewString(), false); status != http.StatusNotFound {
			t.Fatalf("biến thể không có: %d", status)
		}
		if status := client.setActive(product, id, true); status != http.StatusNoContent || !client.product(product).Variants[0].Active {
			t.Fatalf("kích hoạt lại: %d", status)
		}
	})

	t.Run("ac237_4 biến thể lưu chế độ theo dõi sku/lot/serial và dữ liệu riêng; chế độ khác 400; sửa được, sai version 409", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("v4")
		id := client.mustAddVariant(product, "V4-USB", "usb", variantData("serial", "stock_only"))
		variant := client.product(product).Variants[0]
		if variant.Data.TrackingMode != "serial" || *variant.Data.WeightGrams != 250 || *variant.Data.HeightMm != 200 || !slices.Equal(variant.Data.Images, []string{"lamp/1.webp"}) {
			t.Fatalf("dữ liệu riêng: %+v", variant.Data)
		}
		if status, _ := client.addVariant(product, "V4-BAT", "battery", editor, variantData("batch", "stock_only")); status != http.StatusBadRequest {
			t.Fatalf("chế độ lạ: %d", status)
		}
		update := map[string]any{"data": variantData("lot", "stock_only"), "version": client.product(product).Version}
		path := fmt.Sprintf("/admin/products/%s/variants/%s", product, id)
		if status := client.status(http.MethodPut, path, editor, update); status != http.StatusNoContent {
			t.Fatalf("sửa: %d", status)
		}
		if status := client.status(http.MethodPut, path, editor, update); status != http.StatusConflict {
			t.Fatalf("sửa lại version cũ: %d", status)
		}
		if got := pgtest.Scalar[string](t, migratorConnectionString, fmt.Sprintf("SELECT tracking_mode FROM product_variant WHERE id = '%s'", id)); got != "lot" {
			t.Fatalf("tracking_mode = %s", got)
		}
	})

	t.Run("nhóm: không bỏ giá trị/tắt cờ tạo biến thể của thuộc tính biến thể đang dùng (409); sản phẩm có biến thể không đổi nhóm (409)", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("v5")
		client.mustAddVariant(product, "V5-USB", "usb", nil)
		detail := client.product(product)
		version := client.productType(detail.ProductTypeID).Version
		update := func(variant bool, codes ...string) int {
			var values []any
			for _, code := range codes {
				values = append(values, map[string]any{"code": code, "labels": []any{label("vi", code)}})
			}
			return client.status(http.MethodPut, "/admin/product-types/"+detail.ProductTypeID, attributeManager, map[string]any{
				"sortOrder": 0, "names": []any{label("vi", "Đèn")}, "version": version,
				"attributes": []any{
					map[string]any{"code": "power-source", "dataType": "select", "required": true, "variant": variant, "labels": []any{label("vi", "Nguồn")}, "values": values},
					map[string]any{"code": "wattage", "dataType": "number", "unit": "W", "required": false, "variant": false, "labels": []any{label("vi", "W")}, "values": []any{}},
				}})
		}
		if status := update(true, "battery"); status != http.StatusConflict {
			t.Fatalf("bỏ usb đang dùng: %d", status)
		}
		if status := update(false, "usb"); status != http.StatusConflict {
			t.Fatalf("tắt cờ tạo biến thể: %d", status)
		}
		otherType := client.create("/admin/product-types", attributeManager, lamp("v5-other", false))
		if status := client.status(http.MethodPut, "/admin/products/"+product, editor, productBody(otherType, detail.CategoryID, "v5", nil, detail.Version)); status != http.StatusConflict {
			t.Fatalf("đổi nhóm khi có biến thể: %d", status)
		}
	})

	t.Run("ac236_4 thiếu quyền catalog.product.manage 403 khi tạo/sửa/vô hiệu biến thể; 401 khi chưa đăng nhập", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("v6")
		id := client.mustAddVariant(product, "V6-USB", "usb", nil)
		if status, _ := client.addVariant(product, "V6-BAT", "battery", attributeManager, nil); status != http.StatusForbidden {
			t.Fatalf("thêm thiếu quyền: %d", status)
		}
		if status := client.status(http.MethodPost, "/admin/products/"+product+"/variants", anonymous, map[string]any{"sku": "V6-X"}); status != http.StatusUnauthorized {
			t.Fatalf("ẩn danh: %d", status)
		}
		path := fmt.Sprintf("/admin/products/%s/variants/%s", product, id)
		if status := client.status(http.MethodPut, path, attributeManager, map[string]any{"data": variantData("sku", "stock_only"), "version": 0}); status != http.StatusForbidden {
			t.Fatalf("sửa thiếu quyền: %d", status)
		}
		if status := client.status(http.MethodPut, path+"/active", attributeManager, map[string]any{"active": false, "version": 0}); status != http.StatusForbidden {
			t.Fatalf("vô hiệu thiếu quyền: %d", status)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM product_variant WHERE product_id = '%s' AND active", product)); got != 1 {
			t.Fatalf("biến thể đang bán = %d", got)
		}
	})

	t.Run("ac237_5 mã vạch Code128 và QR (SVG) theo SKU; loại sai 400, biến thể không có 404, thiếu quyền 403", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("b1")
		id := client.mustAddVariant(product, "b1-usb", "usb", nil)
		for _, kind := range []string{"code128", "qr"} {
			request, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/admin/products/%s/variants/%s/barcode?kind=%s", server.URL, product, id, kind), nil)
			request.Header.Set(testUserHeader, editor)
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/svg+xml" {
				t.Fatalf("%s: %d %s", kind, response.StatusCode, response.Header.Get("Content-Type"))
			}
		}
		base := fmt.Sprintf("/admin/products/%s/variants/", product)
		type testCase struct {
			path, permissions string
			want              int
		}
		for _, testCase := range []testCase{
			{base + id + "/barcode?kind=ean13", editor, http.StatusBadRequest},
			{base + uuid.NewString() + "/barcode?kind=qr", editor, http.StatusNotFound},
			{"/admin/products/" + uuid.NewString() + "/variants/" + id + "/barcode?kind=qr", editor, http.StatusNotFound},
			{base + id + "/barcode?kind=qr", attributeManager, http.StatusForbidden},
		} {
			if status := client.status(http.MethodGet, testCase.path, testCase.permissions, nil); status != testCase.want {
				t.Errorf("%s: %d", testCase.path, status)
			}
		}
	})

	type supplyView struct {
		SupplyMethod string   `json:"supplyMethod"`
		Available    int32    `json:"available"`
		FromStock    int32    `json:"fromStock"`
		ToMake       int32    `json:"toMake"`
		Unavailable  int32    `json:"unavailable"`
		Labels       []string `json:"labels"`
	}
	supply := func(client apiClient, variant string, quantity int) supplyView {
		client.t.Helper()
		var view supplyView
		client.get(fmt.Sprintf("/variants/%s/supply?quantity=%d", variant, quantity), anonymous, &view)
		return view
	}

	t.Run("ac238_1 biến thể bắt buộc có phương thức cung cấp — thiếu hoặc sai 400, không ghi; lưu và đọc lại đúng", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("m1")
		for _, method := range []any{nil, "preorder"} {
			if status, _ := client.addVariant(product, "M1-USB", "usb", editor, variantData("sku", method)); status != http.StatusBadRequest {
				t.Errorf("phương thức %v: %d", method, status)
			}
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM product_variant WHERE product_id = '%s'", product)); got != 0 {
			t.Fatalf("ghi lọt: %d", got)
		}
		client.mustAddVariant(product, "M1-USB", "usb", variantData("sku", "made_to_order"))
		if got := client.product(product).Variants[0].Data.SupplyMethod; got != "made_to_order" {
			t.Fatalf("phương thức = %s", got)
		}
	})

	t.Run("ac238_2 stock_then_make tách số lượng có sẵn và cần in theo tồn khả dụng (mặc định 0); nháp và biến thể vô hiệu 404", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("m2")
		id := client.mustAddVariant(product, "M2-USB", "usb", variantData("sku", "stock_then_make"))
		if status := client.status(http.MethodGet, "/variants/"+id+"/supply", anonymous, nil); status != http.StatusNotFound {
			t.Fatalf("sản phẩm nháp: %d", status)
		}
		client.publish(product)
		if view := supply(client, id, 5); view.SupplyMethod != "stock_then_make" || view.Available != 0 || view.FromStock != 0 || view.ToMake != 5 ||
			view.Unavailable != 0 || !slices.Equal(view.Labels, []string{"made_to_order"}) {
			t.Fatalf("chưa có tồn: %+v", view)
		}
		client.exec(fmt.Sprintf("INSERT INTO available_stock (variant_id, available, updated_at) VALUES ('%s', 3, now())", id))
		if view := supply(client, id, 5); view.Available != 3 || view.FromStock != 3 || view.ToMake != 2 || view.Unavailable != 0 {
			t.Fatalf("có tồn 3: %+v", view)
		}
		if status := client.status(http.MethodGet, "/variants/"+id+"/supply?quantity=0", anonymous, nil); status != http.StatusBadRequest {
			t.Fatalf("số lượng 0: %d", status)
		}
		if status := client.setActive(product, id, false); status != http.StatusNoContent {
			t.Fatalf("vô hiệu: %d", status)
		}
		if status := client.status(http.MethodGet, "/variants/"+id+"/supply", anonymous, nil); status != http.StatusNotFound {
			t.Fatalf("biến thể vô hiệu: %d", status)
		}
	})

	t.Run("ac238_3 shop (không đăng nhập) nhận nhãn đúng theo phương thức — có sẵn / cần in / hết hàng", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("m3")
		stockOnly := client.mustAddVariant(product, "M3-USB", "usb", variantData("sku", "stock_only"))
		madeToOrder := client.mustAddVariant(product, "M3-BAT", "battery", variantData("sku", "made_to_order"))
		client.publish(product)
		if labels := supply(client, stockOnly, 1).Labels; !slices.Equal(labels, []string{"out_of_stock"}) {
			t.Fatalf("hết hàng: %v", labels)
		}
		if labels := supply(client, madeToOrder, 1).Labels; !slices.Equal(labels, []string{"made_to_order"}) {
			t.Fatalf("in theo đơn: %v", labels)
		}
		client.exec(fmt.Sprintf("INSERT INTO available_stock (variant_id, available, updated_at) VALUES ('%s', 2, now())", stockOnly))
		if view := supply(client, stockOnly, 3); !slices.Equal(view.Labels, []string{"in_stock"}) || view.FromStock != 2 || view.Unavailable != 1 {
			t.Fatalf("có sẵn: %+v", view)
		}
	})

	type priceView struct {
		VariantID string `json:"variantId"`
		Price     int64  `json:"price"`
	}

	t.Run("ac241_1 giá bán bigint VND theo biến thể, cần quyền catalog.price.write; lịch sử ghi giá/ai/lúc nào; order/shop đọc giá hiện hành", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("p1")
		usb := client.mustAddVariant(product, "P1-USB", "usb", nil)
		battery := client.mustAddVariant(product, "P1-BAT", "battery", nil)
		if status := client.setPrice(product, usb, 150_000, editor); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền giá: %d", status)
		}
		if status := client.setPrice(product, usb, 0, pricer); status != http.StatusBadRequest {
			t.Fatalf("giá 0: %d", status)
		}
		for _, price := range []int64{150_000, 3_000_000_000} {
			if status := client.setPrice(product, usb, price, pricer); status != http.StatusNoContent {
				t.Fatalf("giá %d: %d", price, status)
			}
		}
		var history []struct {
			Price     int64  `json:"price"`
			ChangedBy string `json:"changedBy"`
			ChangedAt string `json:"changedAt"`
		}
		client.get(fmt.Sprintf("/admin/products/%s/variants/%s/prices", product, usb), pricer, &history)
		if len(history) != 2 || history[0].Price != 3_000_000_000 || history[1].Price != 150_000 || history[0].ChangedBy != "staff-1" || history[0].ChangedAt < history[1].ChangedAt {
			t.Fatalf("lịch sử giá: %+v", history)
		}
		var prices []priceView
		client.get("/variants/prices?ids="+usb, anonymous, &prices)
		if len(prices) != 0 {
			t.Fatalf("nháp lộ giá: %+v", prices)
		}
		client.publish(product)
		client.get(fmt.Sprintf("/variants/prices?ids=%s&ids=%s", usb, battery), anonymous, &prices)
		if len(prices) != 1 || prices[0] != (priceView{VariantID: usb, Price: 3_000_000_000}) {
			t.Fatalf("giá công khai: %+v", prices)
		}
		if status := client.setActive(product, usb, false); status != http.StatusNoContent {
			t.Fatalf("vô hiệu: %d", status)
		}
		client.get("/variants/prices?ids="+usb, anonymous, &prices)
		if len(prices) != 0 {
			t.Fatalf("biến thể vô hiệu lộ giá: %+v", prices)
		}
		if status := client.status(http.MethodGet, "/variants/prices", anonymous, nil); status != http.StatusBadRequest {
			t.Fatalf("thiếu ids: %d", status)
		}
	})

	t.Run("ac241_2 cấu phần chi phí (quyền catalog.price.write) không đổi giá bán; chi phí chỉ đọc ở API quản trị", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("c1")
		usb := client.mustAddVariant(product, "C1-USB", "usb", nil)
		if status := client.setPrice(product, usb, 200_000, pricer); status != http.StatusNoContent {
			t.Fatalf("giá: %d", status)
		}
		path := fmt.Sprintf("/admin/products/%s/variants/%s/cost", product, usb)
		putCost := func(permissions string, material int64) int {
			return client.status(http.MethodPut, path, permissions, map[string]any{"material": material, "machine": 20_000, "labor": 15_000, "parts": 5_000,
				"postProcessing": 4_000, "waste": 3_000, "packaging": 2_000, "version": client.product(product).Version})
		}
		if status := client.status(http.MethodGet, path, pricer, nil); status != http.StatusNotFound {
			t.Fatalf("chưa ước tính: %d", status)
		}
		if status := putCost(editor, 30_000); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền: %d", status)
		}
		if status := putCost(pricer, -1); status != http.StatusBadRequest {
			t.Fatalf("chi phí âm: %d", status)
		}
		for _, material := range []int64{30_000, 90_000} {
			if status := putCost(pricer, material); status != http.StatusNoContent {
				t.Fatalf("chi phí %d: %d", material, status)
			}
		}
		var cost struct{ Material, Total int64 }
		client.get(path, pricer, &cost)
		if cost.Material != 90_000 || cost.Total != 139_000 {
			t.Fatalf("chi phí: %+v", cost)
		}
		client.publish(product)
		var prices []priceView
		client.get("/variants/prices?ids="+usb, anonymous, &prices)
		if len(prices) != 1 || prices[0].Price != 200_000 {
			t.Fatalf("giá bán đổi theo chi phí: %+v", prices)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM product_variant_price WHERE variant_id = '%s'", usb)); got != 1 {
			t.Fatalf("lịch sử giá = %d", got)
		}
		if status := client.status(http.MethodGet, path, anonymous, nil); status != http.StatusUnauthorized {
			t.Fatalf("ẩn danh đọc chi phí: %d", status)
		}
	})

	t.Run("ac239_2 gửi duyệt thiếu biến thể, giá, media bị 409 kèm danh sách mã thiếu; bổ sung đủ thì gửi được", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("gaps-1", "")
		status, content := client.send(http.MethodPost, "/admin/products/"+product+"/submit", submitter, map[string]any{"version": client.product(product).Version})
		var problem struct {
			Code    string   `json:"code"`
			Details []string `json:"details"`
		}
		if status != http.StatusConflict || json.Unmarshal(content, &problem) != nil || problem.Code != "Product.SubmissionIncomplete" ||
			!slices.Equal(problem.Details, []string{"variant_missing", "media_missing"}) {
			t.Fatalf("thiếu điều kiện: %d %s", status, content)
		}
		if got := client.product(product).Status; got != "draft" {
			t.Fatalf("trạng thái = %s", got)
		}
		client.ready(product, "GAPS-1")
		if status := client.submit(product, submitter); status != http.StatusNoContent {
			t.Fatalf("gửi duyệt khi đủ: %d", status)
		}
	})

	t.Run("ac239_3 duyệt hàng loạt trả kết quả từng sản phẩm; sản phẩm lỗi không rollback sản phẩm khác; lô sai 400, thiếu quyền 403", func(t *testing.T) {
		client := newClient(t)
		ids := []string{client.newProduct("batch-a", ""), client.newProduct("batch-c", ""), client.newProduct("batch-b", ""), client.newProduct("batch-d", ""),
			client.newProduct("batch-e", "")}
		first, second, stale := ids[0], ids[2], ids[3]
		for _, product := range []string{first, second, stale} {
			client.ready(product, strings.ToUpper(strings.ReplaceAll(product[len(product)-8:], "-", "")))
			if status := client.submit(product, submitter); status != http.StatusNoContent {
				t.Fatalf("gửi duyệt: %d", status)
			}
		}
		var items []map[string]any
		for _, id := range ids {
			version := client.product(id).Version
			if id == stale {
				version += 7
			}
			items = append(items, map[string]any{"productId": id, "version": version})
		}
		status, content := client.as(reviewer).send(http.MethodPost, "/admin/products/review-batch", approver, map[string]any{"action": "approve", "items": items})
		var results []struct {
			ProductID string  `json:"productId"`
			Succeeded bool    `json:"succeeded"`
			Code      *string `json:"code"`
		}
		if status != http.StatusOK || json.Unmarshal(content, &results) != nil || len(results) != 5 {
			t.Fatalf("lô duyệt: %d %s", status, content)
		}
		want := []bool{true, false, true, false, false}
		for i, result := range results {
			if result.ProductID != ids[i] || result.Succeeded != want[i] {
				t.Errorf("kết quả %d: %+v", i, result)
			}
		}
		if *results[1].Code != "Product.TransitionInvalid" || *results[3].Code != "Concurrency.VersionConflict" {
			t.Fatalf("mã lỗi: %s %s", *results[1].Code, *results[3].Code)
		}
		statuses := []string{"published", "draft", "published", "in_review", "draft"}
		for i, id := range ids {
			if got := client.product(id).Status; got != statuses[i] {
				t.Errorf("trạng thái %d = %s", i, got)
			}
		}
		if status := client.as(reviewer).status(http.MethodPost, "/admin/products/review-batch", approver, map[string]any{"action": "approve", "items": []any{items[0], items[0]}}); status != http.StatusBadRequest {
			t.Fatalf("lô lặp: %d", status)
		}
		if status := client.as(reviewer).status(http.MethodPost, "/admin/products/review-batch", approver, map[string]any{"action": "publish", "items": items[:1]}); status != http.StatusBadRequest {
			t.Fatalf("hành động lạ: %d", status)
		}
		if status := client.status(http.MethodPost, "/admin/products/review-batch", editor, map[string]any{"action": "approve", "items": items[:1]}); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền: %d", status)
		}
	})

	t.Run("ac239_4 sửa giá/thông tin an toàn của bản published tạo bản sửa nháp; bản đang bán giữ nguyên tới khi duyệt; có khác biệt; người gửi không tự duyệt", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("rev-1", "")
		variant := client.ready(product, "REV-1")
		client.publish(product)
		path := "/admin/products/" + product + "/revision"
		if status := client.status(http.MethodGet, path, editor, nil); status != http.StatusNotFound {
			t.Fatalf("chưa có bản sửa: %d", status)
		}
		if status := client.setPrice(product, variant, 250_000, pricer); status != http.StatusNoContent {
			t.Fatalf("giá vào bản sửa: %d", status)
		}
		if status := client.setSafety(product, []any{text("vi", "Chỉ dùng nguồn 5V")}, []any{}); status != http.StatusNoContent {
			t.Fatalf("an toàn vào bản sửa: %d", status)
		}
		if client.count(fmt.Sprintf("SELECT count(*) FROM product_variant_price WHERE variant_id = '%s'", variant)) != 1 ||
			client.count(fmt.Sprintf("SELECT count(*) FROM product_usage WHERE product_id = '%s'", product)) != 0 {
			t.Fatal("bản đang bán bị đổi trước khi duyệt")
		}
		type revisionBody struct {
			Status  string `json:"status"`
			Version int64  `json:"version"`
			Prices  []struct {
				Current  *int64 `json:"current"`
				Proposed int64  `json:"proposed"`
			} `json:"prices"`
			Safety *struct {
				ProposedUsage []struct{ Text string } `json:"proposedUsage"`
			} `json:"safety"`
		}
		revision := func() revisionBody {
			var body revisionBody
			client.get(path, editor, &body)
			return body
		}
		diff := revision()
		if diff.Status != "draft" || len(diff.Prices) != 1 || *diff.Prices[0].Current != 100_000 || diff.Prices[0].Proposed != 250_000 ||
			diff.Safety == nil || diff.Safety.ProposedUsage[0].Text != "Chỉ dùng nguồn 5V" {
			t.Fatalf("khác biệt: %+v", diff)
		}
		submit := func(version int64) int {
			return client.status(http.MethodPost, path+"/submit", submitter, map[string]any{"version": version})
		}
		review := func(actor, permissions, action string, reason any, version int64) int {
			return client.as(actor).status(http.MethodPost, path+"/review", permissions, map[string]any{"action": action, "reason": reason, "version": version})
		}
		if status := review(reviewer, approver, "approve", nil, diff.Version); status != http.StatusConflict {
			t.Fatalf("duyệt khi chưa gửi: %d", status)
		}
		if status := submit(diff.Version); status != http.StatusNoContent {
			t.Fatalf("gửi bản sửa: %d", status)
		}
		if status := client.setPrice(product, variant, 300_000, pricer); status != http.StatusConflict {
			t.Fatalf("sửa khi chờ duyệt: %d", status)
		}
		inReview := revision()
		if status := review("staff-1", submitter, "approve", nil, inReview.Version); status != http.StatusForbidden {
			t.Fatalf("tự duyệt: %d", status)
		}
		if status := review(reviewer, approver, "reject", nil, inReview.Version); status != http.StatusBadRequest {
			t.Fatalf("từ chối thiếu lý do: %d", status)
		}
		if status := review(reviewer, approver, "reject", "Giá thấp quá", inReview.Version); status != http.StatusNoContent {
			t.Fatalf("từ chối: %d", status)
		}
		rejected := revision()
		if rejected.Status != "rejected" || submit(rejected.Version) != http.StatusNoContent {
			t.Fatalf("gửi lại sau từ chối: %+v", rejected)
		}
		if status := review(reviewer, approver, "approve", nil, revision().Version); status != http.StatusNoContent {
			t.Fatalf("duyệt: %d", status)
		}
		if status := client.status(http.MethodGet, path, editor, nil); status != http.StatusNotFound {
			t.Fatalf("bản sửa đã áp còn mở: %d", status)
		}
		if client.count(fmt.Sprintf("SELECT count(*) FROM product_variant_price WHERE variant_id = '%s'", variant)) != 2 ||
			client.count(fmt.Sprintf("SELECT count(*) FROM product_usage WHERE product_id = '%s'", product)) != 1 || client.product(product).Status != "published" {
			t.Fatal("bản sửa chưa áp vào bản đang bán")
		}
	})

	t.Run("ac239_1 chuyển sai luồng 409; chuyển hợp lệ ghi lịch sử (ai, lúc nào, lý do); người gửi không tự duyệt; quyền submit/approve tách riêng", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("pub-1", "")
		client.ready(product, "PUB-1")
		type testCase struct {
			name, actor, permissions, action string
			reason                           any
			want                             int
		}
		steps := []testCase{
			{"duyệt nháp", reviewer, approver, "approve", nil, http.StatusConflict},
			{"gửi thiếu quyền submit", "", editor, "submit", nil, http.StatusForbidden},
			{"gửi", "", submitter, "submit", nil, http.StatusNoContent},
			{"gửi lại", "", submitter, "submit", nil, http.StatusConflict},
			{"tự duyệt", "", submitter, "approve", nil, http.StatusForbidden},
			{"thiếu quyền approve", reviewer, editor, "approve", nil, http.StatusForbidden},
			{"từ chối thiếu lý do", reviewer, approver, "reject", nil, http.StatusBadRequest},
			{"hành động lạ", reviewer, approver, "publish", nil, http.StatusBadRequest},
			{"từ chối", reviewer, approver, "reject", "Thiếu ảnh", http.StatusNoContent},
			{"gửi lại sau từ chối", "", submitter, "submit", nil, http.StatusNoContent},
			{"duyệt", reviewer, approver, "approve", nil, http.StatusNoContent},
		}
		for _, step := range steps {
			actor := client.as(step.actor)
			var status int
			if step.action == "submit" {
				status = actor.submit(product, step.permissions)
			} else {
				status = actor.review(product, step.action, step.reason, step.permissions)
			}
			if status != step.want {
				t.Fatalf("%s: %d", step.name, status)
			}
		}
		var history []struct {
			FromStatus string  `json:"fromStatus"`
			ToStatus   string  `json:"toStatus"`
			Actor      string  `json:"actor"`
			Reason     *string `json:"reason"`
			ChangedAt  string  `json:"changedAt"`
		}
		client.get("/admin/products/"+product+"/status-history", editor, &history)
		var got []string
		for _, row := range history {
			got = append(got, fmt.Sprintf("%s>%s:%s:%s", row.FromStatus, row.ToStatus, row.Actor, valueOrEmpty(row.Reason)))
		}
		if want := []string{"draft>in_review:staff-1:", "in_review>rejected:staff-2:Thiếu ảnh", "rejected>in_review:staff-1:", "in_review>published:staff-2:"}; !slices.Equal(got, want) {
			t.Fatalf("lịch sử: %v", got)
		}
		if client.product(product).Status != "published" {
			t.Fatal("phải published")
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM search_document WHERE product_id = '%s'", product)); got == 0 {
			t.Fatal("search_document phải có biến thể khi published")
		}
	})

	t.Run("ac240_1 nhóm bắt buộc thông tin an toàn; sản phẩm thiếu thông tin thì gửi duyệt 409, bổ sung rồi gửi được", func(t *testing.T) {
		client := newClient(t)
		productType := client.create("/admin/product-types", attributeManager, lamp("safe-1-type", false))
		if status := client.status(http.MethodPut, "/admin/product-types/"+productType+"/safety", editor,
			map[string]any{"requiresSafetyInfo": true, "warnings": []any{}, "version": 0}); status != http.StatusForbidden {
			t.Fatalf("đặt cờ thiếu quyền: %d", status)
		}
		if status := client.status(http.MethodPut, "/admin/product-types/"+productType+"/safety", attributeManager,
			map[string]any{"requiresSafetyInfo": true, "warnings": []any{text("vi", "Chi tiết nhỏ, không cho trẻ dưới 3 tuổi")}, "version": client.productType(productType).Version}); status != http.StatusNoContent {
			t.Fatalf("đặt cờ: %d", status)
		}
		product := client.newProduct("safe-1", productType)
		client.ready(product, "SAFE-1")
		if status := client.submit(product, submitter); status != http.StatusConflict || client.product(product).Status != "draft" {
			t.Fatalf("gửi khi thiếu an toàn: %d", status)
		}
		if status := client.setSafety(product, []any{text("en", "Use 5V only")}, []any{}); status != http.StatusBadRequest {
			t.Fatalf("thiếu bản vi: %d", status)
		}
		if status := client.setSafety(product, []any{text("vi", "Chỉ dùng nguồn 5V, không quá 60°C")}, []any{}); status != http.StatusNoContent {
			t.Fatalf("bổ sung an toàn: %d", status)
		}
		if status := client.submit(product, submitter); status != http.StatusNoContent {
			t.Fatalf("gửi khi đủ: %d", status)
		}
	})

	t.Run("ac240_2 tuyên bố an toàn không lưu được nếu thiếu tệp căn cứ (không có, chưa đạt kiểm, không phải tệp căn cứ)", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("safe-2", "")
		for _, evidence := range []string{uuid.Nil.String(), uuid.NewString(), client.upload("evidence", "scanning"), client.upload("evidence", "rejected"),
			client.upload("print_file", "ready")} {
			if status := client.setSafety(product, []any{}, []any{claim(evidence, "aquatic_safety")}); status != http.StatusBadRequest {
				t.Errorf("căn cứ %s: %d", evidence, status)
			}
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM product_safety_claim WHERE product_id = '%s'", product)); got != 0 {
			t.Fatalf("ghi lọt: %d", got)
		}
		evidence := client.upload("evidence", "ready")
		if status := client.setSafety(product, []any{}, []any{claim(evidence, "aquatic_safety"), claim(evidence, "material")}); status != http.StatusNoContent {
			t.Fatalf("lưu tuyên bố: %d", status)
		}
		var view struct {
			Claims []struct {
				Kind             string `json:"kind"`
				EvidenceUploadID string `json:"evidenceUploadId"`
			} `json:"claims"`
		}
		client.get("/admin/products/"+product+"/safety", editor, &view)
		if len(view.Claims) != 2 || view.Claims[0].Kind != "aquatic_safety" || view.Claims[1].Kind != "material" || view.Claims[0].EvidenceUploadID != evidence {
			t.Fatalf("tuyên bố: %+v", view)
		}
	})
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
