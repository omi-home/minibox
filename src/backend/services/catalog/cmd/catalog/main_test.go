package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	database "minibox/database/schemas/catalog"
	"minibox/internal/pgtest"
	"minibox/pkg/currentuser"
	"minibox/pkg/migrate"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/app/command"
	"minibox/services/catalog/internal/integrations/malware"
	"minibox/services/catalog/internal/integrations/storage"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

// testUserHeader giả lập authn trong test: giá trị là danh sách quyền ở phạm vi "*" (phân tách dấu phẩy) của nhân viên đã MFA;
// testActorHeader đổi id nhân viên (mặc định staff-1).
const (
	testUserHeader  = "X-Test-Permissions"
	testActorHeader = "X-Test-Actor"
)

func fakeAuthenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if permissions := r.Header.Get(testUserHeader); permissions != "" {
			id := cmp.Or(r.Header.Get(testActorHeader), "staff-1")
			user := currentuser.User{ID: id, Kind: "staff", AuthenticationMethods: []string{"pwd", "mfa"},
				Permissions: map[string][]string{"*": strings.Split(permissions, ",")}}
			r = r.WithContext(currentuser.With(r.Context(), user))
		}
		next.ServeHTTP(w, r)
	})
}

const (
	anonymous        = ""
	categoryManager  = app.PermissionCategoryManage
	curator          = app.PermissionCollectionManage
	attributeManager = app.PermissionAttributeManage
	otherPermission  = "catalog.product.manage"
)

type apiClient struct {
	t      *testing.T
	server *httptest.Server
	// migrator là chuỗi kết nối role catalog_migrator để kiểm trạng thái DB.
	migrator string
	// actor là id nhân viên gửi request (rỗng = staff-1).
	actor string
}

// as trả client gửi request với id nhân viên actor.
func (client apiClient) as(actor string) apiClient {
	client.actor = actor
	return client
}

// send gửi request (route ghi tự kèm Idempotency-Key mới nếu idempotencyKey rỗng); body là giá trị JSON hoá được hoặc nil.
func (client apiClient) send(method, path, permissions string, body any, idempotencyKey ...string) (int, []byte) {
	client.t.Helper()
	var reader io.Reader
	if body != nil {
		content, err := json.Marshal(body)
		if err != nil {
			client.t.Fatal(err)
		}
		reader = strings.NewReader(string(content))
	}
	request, err := http.NewRequest(method, client.server.URL+path, reader)
	if err != nil {
		client.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if permissions != "" {
		request.Header.Set(testUserHeader, permissions)
	}
	if client.actor != "" {
		request.Header.Set(testActorHeader, client.actor)
	}
	key := uuid.NewString()
	if len(idempotencyKey) > 0 {
		key = idempotencyKey[0]
	}
	request.Header.Set("Idempotency-Key", key)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		client.t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		client.t.Fatal(err)
	}
	return response.StatusCode, content
}

func (client apiClient) status(method, path, permissions string, body any) int {
	client.t.Helper()
	status, _ := client.send(method, path, permissions, body)
	return status
}

// get đọc JSON của GET path vào target, yêu cầu 200.
func (client apiClient) get(path, permissions string, target any) {
	client.t.Helper()
	status, content := client.send(http.MethodGet, path, permissions, nil)
	if status != http.StatusOK {
		client.t.Fatalf("GET %s: %d %s", path, status, content)
	}
	if err := json.Unmarshal(content, target); err != nil {
		client.t.Fatalf("GET %s: %v", path, err)
	}
}

// create POST path và trả id mới, yêu cầu 200.
func (client apiClient) create(path, permissions string, body any) string {
	client.t.Helper()
	status, content := client.send(http.MethodPost, path, permissions, body)
	var id string
	if status != http.StatusOK || json.Unmarshal(content, &id) != nil {
		client.t.Fatalf("POST %s: %d %s", path, status, content)
	}
	return id
}

func (client apiClient) count(sql string) int64 {
	client.t.Helper()
	return pgtest.Scalar[int64](client.t, client.migrator, sql)
}

// texts dựng bản dịch vi (và en kèm mô tả "EN" nếu có) với tên = slug.
func texts(viSlug string, enSlug ...string) []map[string]any {
	result := []map[string]any{{"locale": "vi", "name": viSlug, "slug": viSlug}}
	if len(enSlug) > 0 {
		result = append(result, map[string]any{"locale": "en", "name": enSlug[0], "description": "EN", "slug": enSlug[0]})
	}
	return result
}

type translation struct {
	Locale      string  `json:"locale"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Slug        string  `json:"slug"`
}

type categoryAdminNode struct {
	ID       string              `json:"id"`
	ParentID *string             `json:"parentId"`
	Archived bool                `json:"archived"`
	Version  int64               `json:"version"`
	Children []categoryAdminNode `json:"children"`
}

type publicNode struct {
	ID          string       `json:"id"`
	Locale      string       `json:"locale"`
	Description *string      `json:"description"`
	Slug        string       `json:"slug"`
	Children    []publicNode `json:"children"`
}

type taxonAdminRow struct {
	ID       string `json:"id"`
	Archived bool   `json:"archived"`
	Version  int64  `json:"version"`
}

func (client apiClient) createCategory(viSlug, parentID string, enSlug ...string) string {
	client.t.Helper()
	body := map[string]any{"sortOrder": 0, "translations": texts(viSlug, enSlug...)}
	if parentID != "" {
		body["parentId"] = parentID
	}
	return client.create("/admin/categories", categoryManager, body)
}

// adminCategory tìm danh mục id trong cây quản trị.
func (client apiClient) adminCategory(id string) categoryAdminNode {
	client.t.Helper()
	var tree []categoryAdminNode
	client.get("/admin/categories", categoryManager, &tree)
	var find func([]categoryAdminNode) *categoryAdminNode
	find = func(nodes []categoryAdminNode) *categoryAdminNode {
		for i := range nodes {
			if nodes[i].ID == id {
				return &nodes[i]
			}
			if found := find(nodes[i].Children); found != nil {
				return found
			}
		}
		return nil
	}
	node := find(tree)
	if node == nil {
		client.t.Fatalf("không thấy danh mục %s trong cây quản trị", id)
	}
	return *node
}

func (client apiClient) move(id, parentID, permissions string) int {
	client.t.Helper()
	body := map[string]any{"version": client.adminCategory(id).Version}
	if parentID != "" {
		body["parentId"] = parentID
	}
	return client.status(http.MethodPut, "/admin/categories/"+id+"/parent", permissions, body)
}

func (client apiClient) taxonVersion(path, id string) int64 {
	client.t.Helper()
	var rows []taxonAdminRow
	client.get("/admin/"+path, curator, &rows)
	for _, row := range rows {
		if row.ID == id {
			return row.Version
		}
	}
	client.t.Fatalf("không thấy %s %s", path, id)
	return 0
}

func label(locale, text string) map[string]string { return map[string]string{"locale": locale, "label": text} }

// lamp là nhóm sản phẩm mẫu: power-source (select, bắt buộc, 2 giá trị) và wattage (number, đơn vị W).
func lamp(code string, variant bool) map[string]any {
	return map[string]any{
		"code": code, "sortOrder": 0,
		"names": []any{label("vi", "Đèn"), label("en", "Lamp")},
		"attributes": []any{
			map[string]any{"code": "power-source", "dataType": "select", "required": true, "variant": variant,
				"labels": []any{label("vi", "Nguồn điện")},
				"values": []any{
					map[string]any{"code": "usb", "labels": []any{label("vi", "USB")}},
					map[string]any{"code": "battery", "labels": []any{label("vi", "Pin"), label("en", "Battery")}},
				}},
			map[string]any{"code": "wattage", "dataType": "number", "unit": "W", "required": false, "variant": false,
				"labels": []any{label("vi", "Công suất")}, "values": []any{}},
		},
	}
}

type productTypeRow struct {
	ID         string `json:"id"`
	Archived   bool   `json:"archived"`
	Version    int64  `json:"version"`
	Attributes []struct {
		ID       string  `json:"id"`
		Code     string  `json:"code"`
		DataType string  `json:"dataType"`
		Unit     *string `json:"unit"`
		Required bool    `json:"required"`
		Variant  bool    `json:"variant"`
		Values   []struct {
			ID     string `json:"id"`
			Code   string `json:"code"`
			Labels []struct{ Locale, Label string }
		} `json:"values"`
	} `json:"attributes"`
	RequiresSafetyInfo bool `json:"requiresSafetyInfo"`
	Warnings           []struct{ Locale, Text string }
}

func (client apiClient) productType(id string) productTypeRow {
	client.t.Helper()
	var rows []productTypeRow
	client.get("/admin/product-types", attributeManager, &rows)
	for _, row := range rows {
		if row.ID == id {
			return row
		}
	}
	client.t.Fatalf("không thấy nhóm %s", id)
	return productTypeRow{}
}

// startCatalog dựng DB catalog đã bootstrap + migrate (chạy migrate hai lần: lần hai không đổi gì) với role thật và server API
// trên role catalog_app; trả server và chuỗi kết nối role migrator để kiểm/chuẩn bị dữ liệu. Dọn khi test xong.
func startCatalog(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	// Kho không tới được: test không chạm upload thật; test upload dùng startCatalogWithStorage với SeaweedFS.
	objects, err := storage.New(storage.Config{ServiceURL: "http://127.0.0.1:1", AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	server, migratorConnectionString, _ := startCatalogWithStorage(t, objects)
	return server, migratorConnectionString
}

// startCatalogWithStorage chạy catalog trên DB mới đã migrate với kho objects và bộ quét giả (EICAR); trả thêm handler upload
// để test tự chạy bước kiểm nền (không đợi worker).
func startCatalogWithStorage(t *testing.T, objects *storage.Storage) (*httptest.Server, string, *command.Uploads) {
	t.Helper()
	migratorConnectionString, appConnectionString := pgtest.ServiceDB(t, adminConnectionString, serviceName)
	for range 2 {
		if err := migrate.Migrate(context.Background(), migratorConnectionString, serviceName, database.Scripts); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := pgxpool.New(context.Background(), appConnectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	uploads := newUploads(pool, objects, malware.Fake{})
	handler, err := newAPI(pool, fakeAuthenticate, uploads)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server, migratorConnectionString, uploads
}

// Service catalog (phần 1: danh mục, bộ sưu tập/thẻ, nhóm sản phẩm) đi trọn đường trên DB đã bootstrap + migrate với role
// thật; port từ ApiHostTests của bản .NET.
func TestCatalogDiTronDuong(t *testing.T) {
	server, migratorConnectionString := startCatalog(t)
	t.Run("ac236_1 danh mục lồng nhiều cấp; chuyển vào chính nó hoặc vào cháu bị 400, cây không đổi", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		root := client.createCategory("c1-goc", "")
		child := client.createCategory("c1-con", root)
		grandchild := client.createCategory("c1-chau", child)

		if status := client.move(root, grandchild, categoryManager); status != http.StatusBadRequest {
			t.Fatalf("vào cháu: %d", status)
		}
		if status := client.move(root, root, categoryManager); status != http.StatusBadRequest {
			t.Fatalf("vào chính nó: %d", status)
		}
		if node := client.adminCategory(root); node.ParentID != nil || len(node.Children) != 1 || node.Children[0].ID != child {
			t.Fatalf("cây đổi sau lỗi: %+v", node)
		}
		if status := client.move(grandchild, root, categoryManager); status != http.StatusNoContent {
			t.Fatalf("cháu lên root: %d", status)
		}
		if node := client.adminCategory(root); len(node.Children) != 2 {
			t.Fatalf("root phải có 2 con: %+v", node)
		}
		if status := client.move(child, uuid.NewString(), categoryManager); status != http.StatusNotFound {
			t.Fatalf("cha không có: %d", status)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM audit_log WHERE action = 'CategoryMoved' AND aggregate_id = '%s' AND actor = 'staff-1'", grandchild)); got != 1 {
			t.Fatalf("audit CategoryMoved = %d", got)
		}
	})

	t.Run("ac236_4 danh mục: chưa đăng nhập 401, thiếu quyền catalog.category.manage 403 cho mọi thao tác ghi và cây quản trị", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		id := client.createCategory("c4-goc", "")
		body := map[string]any{"sortOrder": 0, "translations": texts("c4-x")}
		if status := client.status(http.MethodPost, "/admin/categories", anonymous, body); status != http.StatusUnauthorized {
			t.Fatalf("ẩn danh: %d", status)
		}
		type testCase struct{ method, path string }
		for _, testCase := range []testCase{
			{http.MethodPost, "/admin/categories"}, {http.MethodPut, "/admin/categories/" + id}, {http.MethodPut, "/admin/categories/" + id + "/parent"},
			{http.MethodDelete, "/admin/categories/" + id + "?version=0"}, {http.MethodGet, "/admin/categories"},
		} {
			if status := client.status(testCase.method, testCase.path, otherPermission, map[string]any{"sortOrder": 0, "translations": texts("c4-y"), "version": 0}); status != http.StatusForbidden {
				t.Errorf("%s %s: %d", testCase.method, testCase.path, status)
			}
		}
		if got := client.count("SELECT count(*) FROM category_translation WHERE slug IN ('c4-x', 'c4-y')"); got != 0 {
			t.Fatalf("ghi lọt: %d", got)
		}
	})

	t.Run("đổi slug lưu lịch sử; slug trùng 409; sai version 409; cây công khai fallback vi; xóa mềm, còn con 422", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		root := client.createCategory("c5-den", "", "c5-lamps")
		child := client.createCategory("c5-den-ngu", root)
		version := client.adminCategory(root).Version
		update := func(version int64, slugs ...string) int {
			return client.status(http.MethodPut, "/admin/categories/"+root, categoryManager, map[string]any{"sortOrder": 0, "translations": texts(slugs[0], slugs[1:]...), "version": version})
		}
		if status := update(version, "c5-den-ngu"); status != http.StatusConflict {
			t.Fatalf("slug trùng: %d", status)
		}
		if status := update(version, "c5-den-moi", "c5-lamps"); status != http.StatusNoContent {
			t.Fatalf("đổi slug: %d", status)
		}
		if status := update(version, "c5-den-x"); status != http.StatusConflict {
			t.Fatalf("sai version: %d", status)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM category_slug_history WHERE category_id = '%s' AND locale = 'vi' AND slug = 'c5-den'", root)); got != 1 {
			t.Fatalf("lịch sử slug = %d", got)
		}

		var tree []publicNode
		client.get("/categories?locale=en", anonymous, &tree)
		index := slices.IndexFunc(tree, func(node publicNode) bool { return node.ID == root })
		if index < 0 || tree[index].Locale != "en" || tree[index].Slug != "c5-lamps" || *tree[index].Description != "EN" ||
			len(tree[index].Children) != 1 || tree[index].Children[0].Locale != "vi" || tree[index].Children[0].Slug != "c5-den-ngu" {
			t.Fatalf("cây công khai en: %+v", tree)
		}
		for _, path := range []string{"/categories?locale=EN!", "/categories?locale=vi%0A", "/tags?locale=vi%0A"} {
			if status := client.status(http.MethodGet, path, anonymous, nil); status != http.StatusBadRequest {
				t.Errorf("%s: %d", path, status)
			}
		}

		if status := client.status(http.MethodDelete, fmt.Sprintf("/admin/categories/%s?version=%d", root, client.adminCategory(root).Version), categoryManager, nil); status != http.StatusUnprocessableEntity {
			t.Fatalf("xóa khi còn con: %d", status)
		}
		if status := client.status(http.MethodDelete, fmt.Sprintf("/admin/categories/%s?version=%d", child, client.adminCategory(child).Version), categoryManager, nil); status != http.StatusNoContent {
			t.Fatalf("xóa con: %d", status)
		}
		client.get("/categories?locale=vi", anonymous, &tree)
		if index := slices.IndexFunc(tree, func(node publicNode) bool { return node.ID == root }); len(tree[index].Children) != 0 {
			t.Fatalf("con đã xóa còn trong cây công khai: %+v", tree[index])
		}
		if !client.adminCategory(child).Archived {
			t.Fatal("cây quản trị phải đánh dấu đã xóa")
		}
		if status := client.status(http.MethodPost, "/admin/categories", categoryManager, map[string]any{"parentId": child, "sortOrder": 0, "translations": texts("c5-moi")}); status != http.StatusNotFound {
			t.Fatalf("tạo dưới cha đã xóa: %d", status)
		}
	})

	t.Run("ac236_4 bộ sưu tập/thẻ: thiếu quyền catalog.collection.manage 403 cho mọi thao tác ghi và danh sách quản trị; 401 khi chưa đăng nhập", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		id := client.create("/admin/collections", curator, map[string]any{"sortOrder": 0, "translations": texts("t4-goc")})
		if status := client.status(http.MethodPost, "/admin/tags", anonymous, map[string]any{"sortOrder": 0, "translations": texts("t4-x")}); status != http.StatusUnauthorized {
			t.Fatalf("ẩn danh: %d", status)
		}
		type testCase struct{ method, path string }
		for _, testCase := range []testCase{
			{http.MethodPost, "/admin/tags"}, {http.MethodPut, "/admin/collections/" + id}, {http.MethodDelete, "/admin/collections/" + id + "?version=0"},
			{http.MethodGet, "/admin/tags"},
		} {
			if status := client.status(testCase.method, testCase.path, categoryManager, map[string]any{"sortOrder": 0, "translations": texts("t4-y"), "version": 0}); status != http.StatusForbidden {
				t.Errorf("%s %s: %d", testCase.method, testCase.path, status)
			}
		}
		if got := client.count("SELECT count(*) FROM taxon_translation WHERE slug IN ('t4-x', 't4-y')"); got != 0 {
			t.Fatalf("ghi lọt: %d", got)
		}
	})

	t.Run("bộ sưu tập: đổi slug lưu lịch sử, slug trùng 409 kể cả với thẻ, sai loại 404; danh sách công khai fallback vi, ẩn đã xóa", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		id := client.create("/admin/collections", curator, map[string]any{"sortOrder": 0, "translations": texts("t5-qua", "t5-gifts")})
		tag := client.create("/admin/tags", curator, map[string]any{"sortOrder": 0, "translations": texts("t5-the")})
		version := client.taxonVersion("collections", id)
		update := func(path string, slugs ...string) int {
			return client.status(http.MethodPut, path, curator, map[string]any{"sortOrder": 0, "translations": texts(slugs[0], slugs[1:]...), "version": version})
		}
		if status := update("/admin/collections/"+id, "t5-the"); status != http.StatusConflict {
			t.Fatalf("slug trùng thẻ: %d", status)
		}
		if status := update("/admin/tags/"+id, "t5-z"); status != http.StatusNotFound {
			t.Fatalf("sai loại: %d", status)
		}
		if status := update("/admin/collections/"+id, "t5-qua-moi", "t5-gifts"); status != http.StatusNoContent {
			t.Fatalf("đổi slug: %d", status)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM taxon_slug_history WHERE taxon_id = '%s' AND locale = 'vi' AND slug = 't5-qua'", id)); got != 1 {
			t.Fatalf("lịch sử slug = %d", got)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM audit_log WHERE action = 'TaxonUpdated' AND aggregate_id = '%s'", id)); got != 1 {
			t.Fatalf("audit TaxonUpdated = %d", got)
		}

		var views []publicNode
		client.get("/collections?locale=en", anonymous, &views)
		if index := slices.IndexFunc(views, func(view publicNode) bool { return view.ID == id }); index < 0 || views[index].Locale != "en" ||
			views[index].Slug != "t5-gifts" || *views[index].Description != "EN" {
			t.Fatalf("bộ sưu tập en: %+v", views)
		}
		client.get("/tags?locale=en", anonymous, &views)
		if index := slices.IndexFunc(views, func(view publicNode) bool { return view.ID == tag }); index < 0 || views[index].Locale != "vi" || views[index].Slug != "t5-the" {
			t.Fatalf("thẻ fallback vi: %+v", views)
		}
		client.get("/tags", anonymous, &views)
		if slices.ContainsFunc(views, func(view publicNode) bool { return view.ID == id }) {
			t.Fatal("bộ sưu tập lọt vào danh sách thẻ")
		}
		if status := client.status(http.MethodDelete, fmt.Sprintf("/admin/tags/%s?version=%d", tag, client.taxonVersion("tags", tag)), curator, nil); status != http.StatusNoContent {
			t.Fatalf("xóa thẻ: %d", status)
		}
		client.get("/tags", anonymous, &views)
		if slices.ContainsFunc(views, func(view publicNode) bool { return view.ID == tag }) {
			t.Fatal("thẻ đã xóa còn công khai")
		}
	})

	t.Run("nhóm sản phẩm: bộ thuộc tính có nhãn dịch; mã trùng 409; biến thể không phải select 400; sửa giữ Id theo mã; xóa mềm", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		id := client.create("/admin/product-types", attributeManager, lamp("p1-lamp", true))
		row := client.productType(id)
		power := row.Attributes[0]
		if len(row.Attributes) != 2 || power.Code != "power-source" || power.DataType != "select" || !power.Required || !power.Variant ||
			power.Values[0].Code != "usb" || power.Values[1].Code != "battery" || power.Values[1].Labels[0].Label != "Battery" ||
			*row.Attributes[1].Unit != "W" || row.Attributes[1].Variant {
			t.Fatalf("bộ thuộc tính: %+v", row)
		}
		if status := client.status(http.MethodPost, "/admin/product-types", attributeManager, lamp("p1-lamp", false)); status != http.StatusConflict {
			t.Fatalf("mã trùng: %d", status)
		}
		badVariant := map[string]any{"code": "p1-pot", "sortOrder": 0, "names": []any{label("vi", "Chậu")},
			"attributes": []any{map[string]any{"code": "height", "dataType": "number", "required": false, "variant": true, "labels": []any{label("vi", "Cao")}, "values": []any{}}}}
		if status := client.status(http.MethodPost, "/admin/product-types", attributeManager, badVariant); status != http.StatusBadRequest {
			t.Fatalf("biến thể number: %d", status)
		}

		update := map[string]any{"sortOrder": 1, "names": []any{label("vi", "Đèn trang trí")}, "version": row.Version,
			"attributes": []any{
				map[string]any{"code": "drainage", "dataType": "boolean", "required": true, "variant": false, "labels": []any{label("vi", "Thoát nước")}, "values": []any{}},
				map[string]any{"code": "power-source", "dataType": "select", "required": false, "variant": true, "labels": []any{label("vi", "Nguồn")},
					"values": []any{map[string]any{"code": "solar", "labels": []any{label("vi", "Mặt trời")}}, map[string]any{"code": "usb", "labels": []any{label("vi", "USB")}}}},
			}}
		if status := client.status(http.MethodPut, "/admin/product-types/"+id, attributeManager, update); status != http.StatusNoContent {
			t.Fatalf("sửa: %d", status)
		}
		if status := client.status(http.MethodPut, "/admin/product-types/"+id, attributeManager, update); status != http.StatusConflict {
			t.Fatalf("sửa lại version cũ: %d", status)
		}
		after := client.productType(id)
		if after.Attributes[0].Code != "drainage" || after.Attributes[1].ID != power.ID || after.Attributes[1].Values[0].Code != "solar" ||
			after.Attributes[1].Values[1].ID != power.Values[0].ID {
			t.Fatalf("sau sửa: %+v", after)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM attribute_value WHERE attribute_id = '%s' AND code = 'battery'", power.ID)); got != 0 {
			t.Fatalf("giá trị bỏ còn trong DB: %d", got)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM audit_log WHERE action = 'ProductTypeUpdated' AND aggregate_id = '%s'", id)); got != 1 {
			t.Fatalf("audit ProductTypeUpdated = %d", got)
		}
		if status := client.status(http.MethodPut, "/admin/product-types/"+uuid.NewString(), attributeManager, update); status != http.StatusNotFound {
			t.Fatalf("nhóm không có: %d", status)
		}

		safety := map[string]any{"requiresSafetyInfo": true, "warnings": []any{map[string]string{"locale": "vi", "text": "Chi tiết nhỏ, không cho trẻ dưới 3 tuổi"}}, "version": after.Version}
		if status := client.status(http.MethodPut, "/admin/product-types/"+id+"/safety", otherPermission, safety); status != http.StatusForbidden {
			t.Fatalf("an toàn thiếu quyền: %d", status)
		}
		if status := client.status(http.MethodPut, "/admin/product-types/"+id+"/safety", attributeManager, safety); status != http.StatusNoContent {
			t.Fatalf("đặt hồ sơ an toàn: %d", status)
		}
		withSafety := client.productType(id)
		if !withSafety.RequiresSafetyInfo || len(withSafety.Warnings) != 1 || len(withSafety.Attributes) != 2 {
			t.Fatalf("hồ sơ an toàn: %+v", withSafety)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM audit_log WHERE action = 'ProductTypeSafetyChanged' AND aggregate_id = '%s'", id)); got != 1 {
			t.Fatalf("audit ProductTypeSafetyChanged = %d", got)
		}

		if status := client.status(http.MethodDelete, fmt.Sprintf("/admin/product-types/%s?version=%d", id, withSafety.Version), attributeManager, nil); status != http.StatusNoContent {
			t.Fatalf("xóa: %d", status)
		}
		if !client.productType(id).Archived {
			t.Fatal("phải đã xóa")
		}
	})

	t.Run("ac236_4 nhóm sản phẩm: thiếu quyền catalog.attribute.manage 403 cho mọi thao tác ghi và danh sách; 401 khi chưa đăng nhập", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		id := client.create("/admin/product-types", attributeManager, lamp("p4-lamp", false))
		if status := client.status(http.MethodPost, "/admin/product-types", anonymous, lamp("p4-x", false)); status != http.StatusUnauthorized {
			t.Fatalf("ẩn danh: %d", status)
		}
		type testCase struct {
			method, path string
			body         any
		}
		for _, testCase := range []testCase{
			{http.MethodPost, "/admin/product-types", lamp("p4-x", false)},
			{http.MethodPut, "/admin/product-types/" + id, map[string]any{"sortOrder": 0, "names": []any{label("vi", "X")}, "attributes": []any{}, "version": 0}},
			{http.MethodDelete, "/admin/product-types/" + id + "?version=0", nil},
			{http.MethodGet, "/admin/product-types", nil},
		} {
			if status := client.status(testCase.method, testCase.path, curator, testCase.body); status != http.StatusForbidden {
				t.Errorf("%s %s: %d", testCase.method, testCase.path, status)
			}
		}
		if got := client.count("SELECT count(*) FROM product_type WHERE code = 'p4-x'"); got != 0 {
			t.Fatalf("ghi lọt: %d", got)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM attribute WHERE product_type_id = '%s'", id)); got != 2 {
			t.Fatalf("thuộc tính bị đổi: %d", got)
		}
	})

	t.Run("tạo nhóm sản phẩm gửi lặp cùng Idempotency-Key trả cùng Id, không tạo thêm (235.9)", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		key := uuid.NewString()
		firstStatus, first := client.send(http.MethodPost, "/admin/product-types", attributeManager, lamp("s3-lamp", false), key)
		againStatus, again := client.send(http.MethodPost, "/admin/product-types", attributeManager, lamp("s3-lamp", false), key)
		if firstStatus != http.StatusOK || againStatus != http.StatusOK || string(first) != string(again) {
			t.Fatalf("lần đầu %d %s, lặp %d %s", firstStatus, first, againStatus, again)
		}
		if got := client.count("SELECT count(*) FROM product_type WHERE code = 's3-lamp'"); got != 1 {
			t.Fatalf("số nhóm = %d", got)
		}
	})

	t.Run("route ghi thiếu Idempotency-Key 400; body lệch hợp đồng 400 request.invalid", func(t *testing.T) {
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}
		if status, _ := client.send(http.MethodPost, "/admin/categories", categoryManager, map[string]any{"sortOrder": 0, "translations": texts("k1")}, ""); status != http.StatusBadRequest {
			t.Fatalf("thiếu khoá: %d", status)
		}
		status, content := client.send(http.MethodPost, "/admin/categories", categoryManager, map[string]any{"sortOrder": "x", "translations": texts("k2")})
		if status != http.StatusBadRequest || !strings.Contains(string(content), "request.invalid") {
			t.Fatalf("body sai kiểu: %d %s", status, content)
		}
	})
}
