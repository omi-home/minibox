package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"minibox/internal/pgtest"
	"minibox/pkg/inbox"
	"minibox/pkg/migrate"
	"minibox/pkg/uow"
	"minibox/services/catalog/database"
	"minibox/services/catalog/internal/consumer"
	localization "minibox/services/localization/contracts"
)

type searchHit struct {
	VariantID string  `json:"variantId"`
	ProductID string  `json:"productId"`
	SKU       string  `json:"sku"`
	Name      string  `json:"name"`
	Slug      string  `json:"slug"`
	Match     string  `json:"match"`
	Score     float32 `json:"score"`
	Price     *int64  `json:"price"`
}

type categoryFacet struct {
	CategoryID string `json:"categoryId"`
	Count      int32  `json:"count"`
}

type attributeFacet struct {
	AttributeID string `json:"attributeId"`
	Value       string `json:"value"`
	Count       int32  `json:"count"`
}

type flagFacets struct {
	InStock    int32 `json:"inStock"`
	NeedsPrint int32 `json:"needsPrint"`
	HasFile    int32 `json:"hasFile"`
}

type searchFacets struct {
	Categories []categoryFacet  `json:"categories"`
	Attributes []attributeFacet `json:"attributes"`
	Flags      flagFacets       `json:"flags"`
}

// search gọi /search và /search/facets cùng tham số (công khai).
func (client apiClient) search(query string) ([]searchHit, searchFacets) {
	client.t.Helper()
	var hits []searchHit
	var facets searchFacets
	client.get("/search?"+query, anonymous, &hits)
	client.get("/search/facets?"+query, anonymous, &facets)
	return hits, facets
}

func (client apiClient) searchText(text string) []searchHit {
	client.t.Helper()
	hits, _ := client.search("q=" + url.QueryEscape(text) + "&limit=50")
	return hits
}

// publishedProduct tạo sản phẩm đủ điều kiện rồi đi luồng gửi duyệt → duyệt (người khác).
func (client apiClient) publishedProduct(slug, sku string) string {
	client.t.Helper()
	product := client.newProduct(slug, "")
	client.ready(product, sku)
	if status := client.submit(product, submitter); status != http.StatusNoContent {
		client.t.Fatalf("gửi duyệt %s: %d", slug, status)
	}
	if status := client.as(reviewer).review(product, "approve", nil, approver); status != http.StatusNoContent {
		client.t.Fatalf("duyệt %s: %d", slug, status)
	}
	return product
}

func (client apiClient) text(sql string) string {
	client.t.Helper()
	return pgtest.Scalar[string](client.t, client.migrator, sql)
}

func productIDs(hits []searchHit) []string {
	ids := make([]string, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.ProductID)
	}
	return ids
}

// explain trả kế hoạch của câu sql trong transaction đã tắt quét tuần tự (setup chạy trước trong cùng transaction).
func explain(t *testing.T, connection *pgx.Conn, setup, sql string) string {
	t.Helper()
	ctx := context.Background()
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if setup != "" {
		if _, err := tx.Exec(ctx, setup); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, "EXPLAIN "+sql)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func connect(t *testing.T, connectionString string) *pgx.Conn {
	t.Helper()
	connection, err := pgx.Connect(context.Background(), connectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(context.Background()) })
	return connection
}

func repositoryRoot() string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", "..", "..")
}

// Tìm kiếm, sản phẩm công khai, slug cũ và sự kiện tích hợp (phần 4, #624) đi trọn đường trên DB đã migrate với role thật.
func TestCuaHangVaTimKiem(t *testing.T) {
	server, migratorConnectionString := startCatalog(t)
	newClient := func(t *testing.T) apiClient {
		return apiClient{t: t, server: server, migrator: migratorConnectionString}
	}

	t.Run("ac244_4 search_document chỉ có biến thể đang hoạt động của sản phẩm published; tên chuẩn hoá bỏ dấu + lower", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("srch-1", "")
		variant := client.ready(product, "SRCH-1")
		rows := func() int64 {
			return client.count(fmt.Sprintf("SELECT count(*) FROM search_document WHERE product_id = '%s'", product))
		}
		if rows() != 0 || client.submit(product, submitter) != http.StatusNoContent || rows() != 0 {
			t.Fatal("nháp/chờ duyệt có trong search_document")
		}
		reviewerClient := client.as(reviewer)
		if reviewerClient.review(product, "approve", nil, approver) != http.StatusNoContent || rows() < 1 {
			t.Fatal("published không có trong search_document")
		}
		if name := client.text(fmt.Sprintf("SELECT name_norm FROM search_document WHERE variant_id = '%s' AND locale = 'vi'", variant)); name != "den ngu" {
			t.Fatalf("name_norm: %q", name)
		}
		if reviewerClient.review(product, "pause", "kiểm tra", approver) != http.StatusNoContent || rows() != 0 {
			t.Fatal("paused còn trong search_document")
		}
		if reviewerClient.review(product, "resume", nil, approver) != http.StatusNoContent || rows() < 1 {
			t.Fatal("resume không dựng lại")
		}
		if client.setActive(product, variant, false) != http.StatusNoContent || rows() != 0 {
			t.Fatal("biến thể tắt còn trong search_document")
		}
		if client.setActive(product, variant, true) != http.StatusNoContent || reviewerClient.review(product, "archive", nil, approver) != http.StatusNoContent || rows() != 0 {
			t.Fatal("archived còn trong search_document")
		}
	})

	t.Run("ac244_1 tìm 'den ngu' (không dấu, hoa/thường) ra sản phẩm 'Đèn ngủ'; nháp không lọt vào kết quả", func(t *testing.T) {
		client := newClient(t)
		published := client.publishedProduct("srch-a1", "SRCHA-1")
		draft := client.newProduct("srch-a1d", "")
		client.ready(draft, "SRCHA-D")
		for _, text := range []string{"den ngu", "ĐÈN NGỦ", "Đèn ngủ"} {
			hits := client.searchText(text)
			if !slices.ContainsFunc(hits, func(hit searchHit) bool { return hit.ProductID == published && hit.Name == "Đèn ngủ" }) ||
				slices.Contains(productIDs(hits), draft) {
				t.Fatalf("%q: %+v", text, hits)
			}
		}
	})

	t.Run("ac244_2 lỗi gõ một ký tự vẫn ra sản phẩm, đánh dấu gợi ý", func(t *testing.T) {
		client := newClient(t)
		product := client.publishedProduct("srch-a2", "SRCHA-2")
		hits := client.searchText("den nggu")
		index := slices.IndexFunc(hits, func(hit searchHit) bool { return hit.ProductID == product })
		if index < 0 || hits[index].Match != "suggestion" {
			t.Fatalf("gõ sai: %+v", hits)
		}
		if !slices.Contains(productIDs(client.searchText("dèn ngu")), product) || len(client.searchText("zzzzqqqq")) != 0 {
			t.Fatal("gõ sai dấu/không khớp")
		}
	})

	t.Run("ac244_3 đúng SKU (không phân biệt hoa/thường) đứng đầu; tìm tên dùng GIN trigram", func(t *testing.T) {
		client := newClient(t)
		product := client.publishedProduct("srch-a3", "SRCHA-3")
		variant := client.product(product).Variants[0].ID
		for _, text := range []string{"SRCHA-3", "srcha-3"} {
			hits := client.searchText(text)
			if len(hits) == 0 || hits[0].VariantID != variant || hits[0].Match != "sku" {
				t.Fatalf("%q: %+v", text, hits)
			}
		}
		plan := explain(t, connect(t, migratorConnectionString), "", "SELECT 1 FROM search_document WHERE name_norm % 'den ngu'")
		if !strings.Contains(plan, "search_document_name_trgm") {
			t.Fatal(plan)
		}
	})

	t.Run("ac244_5 bộ lọc và sắp xếp kết hợp được; facet đếm đúng trên tập đã lọc; tham số sai 400", func(t *testing.T) {
		client := newClient(t)
		first := client.publishedProduct("srch-f-a", "SRCHF-A")
		second := client.publishedProduct("srch-f-b", "SRCHF-B")
		third := client.publishedProduct("srch-f-c", "SRCHF-C")
		category := client.text(fmt.Sprintf("SELECT category_id::text FROM product WHERE id = '%s'", first))
		variantOf := func(product string) string { return client.product(product).Variants[0].ID }
		firstVariant, secondVariant, thirdVariant := variantOf(first), variantOf(second), variantOf(third)
		client.exec(fmt.Sprintf(`UPDATE product SET category_id = '%[1]s' WHERE id IN ('%[2]s', '%[3]s');
			UPDATE product_variant SET supply_method = 'stock_only' WHERE id = '%[4]s';
			UPDATE product_variant SET supply_method = 'made_to_order', price = 300000 WHERE id = '%[5]s';
			UPDATE product_variant SET supply_method = 'stock_then_make', price = 200000 WHERE id = '%[6]s';
			INSERT INTO available_stock (variant_id, available, updated_at) VALUES ('%[4]s', 5, now()), ('%[6]s', 0, now());
			INSERT INTO digital_file (id, product_id, variant_id, name, created_at) VALUES ('%[7]s', '%[8]s', NULL, 'f.stl', now());
			INSERT INTO product_stats (product_id, sold_count, rating) VALUES ('%[2]s', 10, 3), ('%[8]s', 5, 4.5)`,
			category, second, third, firstVariant, secondVariant, thirdVariant, uuid.NewString(), third))
		order := func(filter string) []string {
			hits, _ := client.search("categoryId=" + category + "&" + filter)
			return productIDs(hits)
		}
		cases := []struct {
			filter string
			want   []string
		}{
			{"sort=price_asc", []string{first, third, second}},
			{"sort=price_desc", []string{second, third, first}},
			{"sort=newest", []string{third, second, first}},
			{"sort=bestseller", []string{second, third, first}},
			{"sort=rating", []string{third, second, first}},
			{"minPrice=150000&sort=price_desc", []string{second, third}},
			{"minPrice=150000&maxPrice=250000", []string{third}},
			{"inStock=true", []string{first}},
			{"hasFile=true", []string{third}},
			{"needsPrint=true&sort=bestseller", []string{second, third}},
			{"needsPrint=true&hasFile=true&minPrice=150000", []string{third}},
		}
		for _, testCase := range cases {
			if got := order(testCase.filter); !slices.Equal(got, testCase.want) {
				t.Fatalf("%s: %v, muốn %v", testCase.filter, got, testCase.want)
			}
		}

		_, all := client.search("categoryId=" + category)
		if !slices.Equal(all.Categories, []categoryFacet{{category, 3}}) || all.Flags != (flagFacets{InStock: 1, NeedsPrint: 2, HasFile: 1}) {
			t.Fatalf("facet: %+v", all)
		}
		filteredHits, filtered := client.search("categoryId=" + category + "&minPrice=150000")
		if !slices.Equal(filtered.Categories, []categoryFacet{{category, 2}}) || filtered.Flags != (flagFacets{0, 2, 1}) || len(filteredHits) != 2 {
			t.Fatalf("facet đã lọc: %+v", filtered)
		}
		// Mỗi sản phẩm có nhóm riêng nên thuộc tính riêng: mỗi giá trị đếm 1 và lọc ra đúng sản phẩm đó.
		if len(all.Attributes) == 0 || slices.ContainsFunc(all.Attributes, func(facet attributeFacet) bool { return facet.Count != 1 }) {
			t.Fatalf("facet thuộc tính: %+v", all.Attributes)
		}
		attribute := all.Attributes[0]
		byAttribute, _ := client.search(fmt.Sprintf("categoryId=%s&attributeId=%s&attributeValue=%s", category, attribute.AttributeID, url.QueryEscape(attribute.Value)))
		missing, _ := client.search(fmt.Sprintf("categoryId=%s&attributeId=%s&attributeValue=khong-co", category, attribute.AttributeID))
		if len(byAttribute) != 1 || len(missing) != 0 {
			t.Fatalf("lọc thuộc tính: %d %d", len(byAttribute), len(missing))
		}
		for _, path := range []string{"/search?sort=lung-tung&q=den", "/search", "/search/facets",
			"/search?categoryId=" + category + "&minPrice=5&maxPrice=1", "/search?categoryId=" + category + "&attributeId=" + attribute.AttributeID,
			"/search?q=den&limit=51", "/search?q=den&locale=EN!"} {
			if status := client.status(http.MethodGet, path, anonymous, nil); status != http.StatusBadRequest {
				t.Fatalf("%s: %d", path, status)
			}
		}
	})

	t.Run("trang danh mục gồm sản phẩm của danh mục con; trang bộ sưu tập lọc theo taxonId; hit có slug sản phẩm theo locale", func(t *testing.T) {
		client := newClient(t)
		parent := client.createCategory("tree-parent", "")
		child := client.createCategory("tree-child", parent)
		inParent := client.publishedProduct("tree-a", "TREE-A")
		inChild := client.publishedProduct("tree-b", "TREE-B")
		elsewhere := client.publishedProduct("tree-c", "TREE-C")
		collection := client.create("/admin/collections", curator, map[string]any{"sortOrder": 0, "translations": texts("tree-col")})
		client.exec(fmt.Sprintf(`UPDATE product SET category_id = '%[1]s' WHERE id = '%[3]s';
			UPDATE product SET category_id = '%[2]s' WHERE id = '%[4]s';
			INSERT INTO product_taxon (product_id, taxon_id) VALUES ('%[4]s', '%[5]s'), ('%[6]s', '%[5]s')`,
			parent, child, inParent, inChild, collection, elsewhere))
		sorted := func(ids []string) []string { slices.Sort(ids); return ids }
		byParent, parentFacets := client.search("categoryId=" + parent)
		if got, want := sorted(productIDs(byParent)), sorted([]string{inParent, inChild}); !slices.Equal(got, want) {
			t.Fatalf("danh mục cha: %v, muốn %v", got, want)
		}
		if facets := parentFacets.Categories; len(facets) != 2 || !slices.Contains(facets, categoryFacet{child, 1}) || !slices.Contains(facets, categoryFacet{parent, 1}) {
			t.Fatalf("facet danh mục cha: %+v", facets)
		}
		if byChild, _ := client.search("categoryId=" + child); !slices.Equal(productIDs(byChild), []string{inChild}) {
			t.Fatalf("danh mục con: %v", productIDs(byChild))
		}
		byCollection, _ := client.search("taxonId=" + collection)
		if got, want := sorted(productIDs(byCollection)), sorted([]string{inChild, elsewhere}); !slices.Equal(got, want) {
			t.Fatalf("bộ sưu tập: %v, muốn %v", got, want)
		}
		if both, _ := client.search("taxonId=" + collection + "&categoryId=" + parent); !slices.Equal(productIDs(both), []string{inChild}) {
			t.Fatalf("bộ sưu tập + danh mục: %v", productIDs(both))
		}
		var english []searchHit
		client.get("/search?locale=en&taxonId="+collection+"&q="+url.QueryEscape("night lamp"), anonymous, &english)
		if index := slices.IndexFunc(english, func(hit searchHit) bool { return hit.ProductID == inChild }); index < 0 || english[index].Slug != "tree-b-en" {
			t.Fatalf("slug en: %+v", english)
		}
		if index := slices.IndexFunc(byParent, func(hit searchHit) bool { return hit.ProductID == inParent }); byParent[index].Slug != "tree-a" {
			t.Fatalf("slug vi: %+v", byParent)
		}
		if status := client.status(http.MethodGet, "/search?taxonId=khong-phai-uuid", anonymous, nil); status != http.StatusBadRequest {
			t.Fatalf("taxonId sai: %d", status)
		}
	})

	t.Run("ac245_2 với seed demo 5.000 SKU, tìm tên và SKU dùng chỉ mục GIN trigram/B-tree, không quét tuần tự search_document", func(t *testing.T) {
		seed, err := os.ReadFile(filepath.Join(repositoryRoot(), "database", "seed", "demo", "10_catalog-search-5000.sql"))
		if err != nil {
			t.Fatal(err)
		}
		// Seed tạo bảng tạm (role migrator không có quyền TEMP) nên chạy bằng admin trên DB của test.
		serviceConfig, err := pgx.ParseConfig(migratorConnectionString)
		if err != nil {
			t.Fatal(err)
		}
		adminConfig, err := pgx.ParseConfig(adminConnectionString)
		if err != nil {
			t.Fatal(err)
		}
		adminConfig.Database = serviceConfig.Database
		connection, err := pgx.ConnectConfig(context.Background(), adminConfig)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = connection.Close(context.Background()) })
		// Seed dùng SET LOCAL nên chạy trong transaction của explain (hoàn tác, không ảnh hưởng test khác). Ở 5.000 dòng planner tự
		// chọn quét tuần tự (rẻ hơn), explain tắt nó để kiểm truy vấn dùng được chỉ mục khi bảng lớn lên. Cùng dạng điều kiện với
		// truy vấn tìm kiếm: SKU chính xác OR tên chứa cụm OR tên gần đúng.
		byName := explain(t, connection, string(seed), "SELECT 1 FROM search_document d WHERE d.sku = 'DEMO-00042' OR d.name_norm LIKE '%robot gom den mau 0042%' OR d.name_norm % 'robot gom den mau 0042'")
		if !strings.Contains(byName, "BitmapOr") || !strings.Contains(byName, "search_document_name_trgm") || !strings.Contains(byName, "search_document_sku_idx") ||
			strings.Contains(byName, "Seq Scan on search_document") {
			t.Fatal(byName)
		}
		if sku := explain(t, connection, string(seed), "SELECT 1 FROM search_document d WHERE d.sku = 'DEMO-00042'"); !strings.Contains(sku, "search_document_sku_idx") {
			t.Fatal(sku)
		}
	})

	t.Run("ac246_1 API công khai trả 404 cho sản phẩm không published (nháp, chờ duyệt, tạm dừng); published thì 200", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("pub-1", "")
		variant := client.ready(product, "PUB-1")
		allHidden := func(stage string) {
			for _, path := range []string{"/products/pub-1", "/products/pub-1-en?locale=en", "/products/" + product + "/safety", "/variants/" + variant + "/supply"} {
				if status := client.status(http.MethodGet, path, anonymous, nil); status != http.StatusNotFound {
					t.Fatalf("%s %s: %d", stage, path, status)
				}
			}
			var prices []json.RawMessage
			if client.get("/variants/prices?ids="+variant, anonymous, &prices); len(prices) != 0 {
				t.Fatalf("%s: lộ giá", stage)
			}
		}
		allHidden("draft")
		if client.submit(product, submitter) != http.StatusNoContent {
			t.Fatal("gửi duyệt")
		}
		allHidden("in_review")
		if client.as(reviewer).review(product, "approve", nil, approver) != http.StatusNoContent || client.status(http.MethodGet, "/products/pub-1", anonymous, nil) != http.StatusOK {
			t.Fatal("published không đọc được")
		}
		if client.as(reviewer).review(product, "pause", "hết hàng", approver) != http.StatusNoContent {
			t.Fatal("tạm dừng")
		}
		allHidden("paused")
		if status := client.status(http.MethodGet, "/products/pub-1?locale=EN!", anonymous, nil); status != http.StatusBadRequest {
			t.Fatalf("locale sai: %d", status)
		}
	})

	t.Run("ac246_3 chi tiết sản phẩm công khai không chứa key/URL bucket catalog-files", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("pub-3", "")
		client.ready(product, "PUB-3")
		client.publish(product)
		_, raw := client.send(http.MethodGet, "/products/pub-3", anonymous, nil)
		for _, secret := range []string{"lamp/1.webp", "catalog-files", "quarantine/"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("lộ %s: %s", secret, raw)
			}
		}
	})

	t.Run("ac246_4 chi tiết công khai chỉ có trường hiển thị; biến thể vô hiệu bị ẩn; bản dịch theo locale có fallback", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("pub-4", "")
		variant := client.ready(product, "PUB-4")
		if status := client.status(http.MethodPut, fmt.Sprintf("/admin/products/%s/variants/%s/cost", product, variant), pricer, map[string]any{
			"material": 30_000, "machine": 20_000, "labor": 15_000, "parts": 5_000, "postProcessing": 4_000, "waste": 3_000, "packaging": 2_000,
			"version": client.product(product).Version}); status != http.StatusNoContent {
			t.Fatalf("chi phí: %d", status)
		}
		client.publish(product)
		var vi map[string]json.RawMessage
		client.get("/products/pub-4", anonymous, &vi)
		if keys := sortedKeys(vi); !slices.Equal(keys, []string{"alternates", "attributes", "categoryId", "description", "id", "locale", "media", "name",
			"options", "seoDescription", "seoTitle", "slug", "specs", "taxonIds", "variants"}) {
			t.Fatalf("trường: %v", keys)
		}
		var view struct {
			Locale, Name, Slug string
			SeoTitle           *string
			Variants           []map[string]json.RawMessage
			Media              []map[string]json.RawMessage
			Alternates         []struct{ Locale, Slug string }
		}
		client.get("/products/pub-4", anonymous, &view)
		if len(view.Variants) != 1 || !slices.Equal(sortedKeys(view.Variants[0]), []string{"hasFile", "id", "options", "price", "sku"}) ||
			string(view.Variants[0]["price"]) != "100000" || string(view.Variants[0]["sku"]) != `"PUB-4"` {
			t.Fatalf("biến thể: %+v", view.Variants)
		}
		if len(view.Media) != 1 || !slices.Equal(sortedKeys(view.Media[0]), []string{"alt", "mediaId", "variantId"}) {
			t.Fatalf("media: %+v", view.Media)
		}
		if view.Locale != "vi" || view.Name != "Đèn ngủ" || view.SeoTitle == nil || *view.SeoTitle != "Đèn ngủ gốm" ||
			fmt.Sprint(view.Alternates) != "[{en pub-4-en} {vi pub-4}]" {
			t.Fatalf("vi: %+v", view)
		}
		var english struct {
			Locale, Name, Slug string
			Media              []struct{ Alt *string }
		}
		client.get("/products/pub-4-en?locale=en", anonymous, &english)
		if english.Locale != "en" || english.Name != "Night lamp" || english.Slug != "pub-4-en" || len(english.Media) != 1 ||
			english.Media[0].Alt == nil || *english.Media[0].Alt != "Ảnh" {
			t.Fatalf("en: %+v", english)
		}
		_, raw := client.send(http.MethodGet, "/products/pub-4", anonymous, nil)
		for _, secret := range []string{"material", "cost", `"status"`, "version", "supplyMethod", "trackingMode", "license", "evidence", "note"} {
			if strings.Contains(strings.ToLower(string(raw)), strings.ToLower(secret)) {
				t.Fatalf("lộ %s: %s", secret, raw)
			}
		}
		client.exec(fmt.Sprintf("UPDATE product_variant SET active = false WHERE id = '%s'", variant))
		client.get("/products/pub-4", anonymous, &view)
		if len(view.Variants) != 0 {
			t.Fatalf("biến thể vô hiệu còn hiện: %+v", view.Variants)
		}
	})

	t.Run("ac250_2 chi tiết công khai: thuộc tính tạo biến thể và thông số kèm nhãn theo locale có fallback; biến thể có cờ hasFile", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("pub-opt")
		client.mustAddVariant(product, "OPT-USB", "usb", nil)
		battery := client.mustAddVariant(product, "OPT-BAT", "battery", nil)
		client.exec(fmt.Sprintf("INSERT INTO digital_file (id, product_id, variant_id, name, created_at) VALUES ('%s', '%s', '%s', 'f.stl', now())",
			uuid.NewString(), product, battery))
		client.publish(product)
		var view struct {
			Options []struct {
				Code, Label string
				Values      []struct{ Code, Label string }
			}
			Specs []struct {
				Code, Label, DataType string
				Unit                  *string
				Values                []string
			}
			Variants []struct {
				Sku     string
				HasFile bool
			}
		}
		client.get("/products/pub-opt-en?locale=en", anonymous, &view)
		if fmt.Sprint(view.Options) != "[{power-source Nguồn điện [{usb USB} {battery Battery}]}]" {
			t.Fatalf("thuộc tính tạo biến thể: %+v", view.Options)
		}
		if len(view.Specs) != 1 || view.Specs[0].Code != "wattage" || view.Specs[0].Label != "Công suất" || view.Specs[0].DataType != "number" ||
			view.Specs[0].Unit == nil || *view.Specs[0].Unit != "W" || fmt.Sprint(view.Specs[0].Values) != "[5]" {
			t.Fatalf("thông số (thuộc tính mô tả, không gồm thuộc tính tạo biến thể): %+v", view.Specs)
		}
		var plain struct {
			Specs []struct {
				Code   string
				Values []string
			}
		}
		plainProduct := client.newProduct("pub-spec", "")
		client.ready(plainProduct, "SPEC-1")
		client.publish(plainProduct)
		client.get("/products/pub-spec-en?locale=en", anonymous, &plain)
		if fmt.Sprint(plain.Specs) != "[{power-source [USB]} {wattage [5.5]}]" {
			t.Fatalf("thông số select hiện nhãn giá trị theo locale có fallback: %+v", plain.Specs)
		}
		files := map[string]bool{}
		for _, variant := range view.Variants {
			files[variant.Sku] = variant.HasFile
		}
		if fmt.Sprint(files) != "map[OPT-BAT:true OPT-USB:false]" {
			t.Fatalf("hasFile: %v", files)
		}
	})

	t.Run("ac240_3 trang sản phẩm hiện cảnh báo nhóm + thông tin sử dụng + tuyên bố theo locale có fallback; chưa xuất bản 404, không lộ tệp căn cứ", func(t *testing.T) {
		client := newClient(t)
		productType := client.create("/admin/product-types", attributeManager, lamp("safe-3-type", false))
		if status := client.status(http.MethodPut, "/admin/product-types/"+productType+"/safety", attributeManager, map[string]any{"requiresSafetyInfo": false,
			"warnings": []any{text("vi", "Cảnh báo điện: không dùng khi ẩm ướt"), text("en", "Electrical warning: keep dry")},
			"version":  client.productType(productType).Version}); status != http.StatusNoContent {
			t.Fatalf("cảnh báo nhóm: %d", status)
		}
		product := client.newProduct("safe-3", productType)
		evidence := client.upload("evidence", "ready")
		if status := client.setSafety(product, []any{text("vi", "Lau bằng khăn khô")}, []any{claim(evidence, "aquatic_safety")}); status != http.StatusNoContent {
			t.Fatalf("hồ sơ an toàn: %d", status)
		}
		if status := client.status(http.MethodGet, "/products/"+product+"/safety", anonymous, nil); status != http.StatusNotFound {
			t.Fatalf("chưa xuất bản: %d", status)
		}
		client.publish(product)
		type safetyView struct {
			Warning, Usage *string
			Claims         []struct{ Kind, Statement string }
		}
		var english, vietnamese safetyView
		client.get("/products/"+product+"/safety?locale=en", anonymous, &english)
		if *english.Warning != "Electrical warning: keep dry" || *english.Usage != "Lau bằng khăn khô" || len(english.Claims) != 1 ||
			english.Claims[0] != (struct{ Kind, Statement string }{"aquatic_safety", "Fish safe"}) {
			t.Fatalf("en: %+v", english)
		}
		client.get("/products/"+product+"/safety", anonymous, &vietnamese)
		if *vietnamese.Warning != "Cảnh báo điện: không dùng khi ẩm ướt" {
			t.Fatalf("vi: %+v", vietnamese)
		}
		if _, raw := client.send(http.MethodGet, "/products/"+product+"/safety?locale=vi", anonymous, nil); strings.Contains(strings.ToLower(string(raw)), "evidence") {
			t.Fatalf("lộ tệp căn cứ: %s", raw)
		}
	})

	t.Run("ac246_2 ac246_3 quét mọi route công khai: không lộ sản phẩm nháp/chờ duyệt/tạm dừng/lưu trữ, danh mục/bộ sưu tập đã xoá hay key file in riêng tư", func(t *testing.T) {
		client := newClient(t)
		category := client.createCategory("leak-cat", "")
		type leakProduct struct{ id, variant, slug, sku, upload string }
		// newLeakProduct tạo sản phẩm đủ điều kiện xuất bản trong category, đổi slug (để có slug cũ) và gắn một file in riêng tư.
		newLeakProduct := func(slug string) leakProduct {
			t.Helper()
			productType := client.create("/admin/product-types", attributeManager, lamp(slug+"-type", false))
			id := client.create("/admin/products", editor, productBody(productType, category, slug+"-old", nil))
			if status := client.status(http.MethodPut, "/admin/products/"+id, editor, productBody(productType, category, slug, nil, client.product(id).Version)); status != http.StatusNoContent {
				t.Fatalf("đổi slug %s: %d", slug, status)
			}
			sku := strings.ToUpper(slug)
			variant := client.ready(id, sku)
			file := client.newFile(id)
			if status := client.setRights(id, file, source("own", "", true, true, false, "", false), nil); status != http.StatusNoContent {
				t.Fatalf("quyền file %s: %d", slug, status)
			}
			upload := client.text(fmt.Sprintf("SELECT upload_id::text FROM file_version WHERE file_id = '%s'", file))
			return leakProduct{id: id, variant: variant, slug: slug, sku: sku, upload: upload}
		}
		shown := newLeakProduct("leak-shown")
		draft := newLeakProduct("leak-draft")
		inReview := newLeakProduct("leak-review")
		paused := newLeakProduct("leak-paused")
		archived := newLeakProduct("leak-archived")
		reviewerClient := client.as(reviewer)
		for _, product := range []leakProduct{shown, inReview, paused, archived} {
			if status := client.submit(product.id, submitter); status != http.StatusNoContent {
				t.Fatalf("gửi duyệt %s: %d", product.slug, status)
			}
		}
		for _, product := range []leakProduct{shown, paused, archived} {
			if status := reviewerClient.review(product.id, "approve", nil, approver); status != http.StatusNoContent {
				t.Fatalf("duyệt %s: %d", product.slug, status)
			}
		}
		if reviewerClient.review(paused.id, "pause", "kiểm tra", approver) != http.StatusNoContent ||
			reviewerClient.review(archived.id, "archive", nil, approver) != http.StatusNoContent {
			t.Fatal("tạm dừng/lưu trữ")
		}

		// Danh mục và bộ sưu tập đổi slug rồi bị xoá mềm: slug cũ không còn dẫn tới đâu, không còn trong cây công khai.
		goneCategory := client.createCategory("leak-gone", "")
		if status := client.status(http.MethodPut, "/admin/categories/"+goneCategory, categoryManager, map[string]any{"sortOrder": 0,
			"translations": texts("leak-gone2"), "version": client.adminCategory(goneCategory).Version}); status != http.StatusNoContent {
			t.Fatalf("đổi slug danh mục: %d", status)
		}
		if status := client.status(http.MethodDelete, fmt.Sprintf("/admin/categories/%s?version=%d", goneCategory, client.adminCategory(goneCategory).Version),
			categoryManager, nil); status != http.StatusNoContent {
			t.Fatalf("xoá danh mục: %d", status)
		}
		goneCollection := client.create("/admin/collections", curator, map[string]any{"sortOrder": 0, "translations": texts("leak-col")})
		if status := client.status(http.MethodPut, "/admin/collections/"+goneCollection, curator, map[string]any{"sortOrder": 0,
			"translations": texts("leak-col2"), "version": client.taxonVersion("collections", goneCollection)}); status != http.StatusNoContent {
			t.Fatalf("đổi slug bộ sưu tập: %d", status)
		}
		if status := client.status(http.MethodDelete, fmt.Sprintf("/admin/collections/%s?version=%d", goneCollection, client.taxonVersion("collections", goneCollection)),
			curator, nil); status != http.StatusNoContent {
			t.Fatalf("xoá bộ sưu tập: %d", status)
		}

		type response struct{ path, body string }
		var responses []response
		scanned := map[string]bool{}
		// scan gọi path ẩn danh, ghi nhận route template đã quét; wantStatus 0 = không kiểm mã.
		scan := func(template, path string, wantStatus int) {
			t.Helper()
			scanned[template] = true
			status, body := client.send(http.MethodGet, path, anonymous, nil)
			if wantStatus != 0 && status != wantStatus {
				t.Fatalf("%s: %d, muốn %d: %s", path, status, wantStatus, body)
			}
			responses = append(responses, response{path, string(body)})
		}
		hidden := []leakProduct{draft, inReview, paused, archived}
		variants := []string{shown.variant}
		for _, locale := range []string{"vi", "en"} {
			for _, template := range []string{"/categories", "/collections", "/tags"} {
				scan(template, template+"?locale="+locale, http.StatusOK)
			}
			scan("/search", "/search?limit=50&categoryId="+category+"&locale="+locale, http.StatusOK)
			scan("/search/facets", "/search/facets?categoryId="+category+"&locale="+locale, http.StatusOK)
		}
		for _, product := range append(hidden, shown) {
			isShown := product == shown
			productStatus, redirectStatus := http.StatusNotFound, http.StatusNotFound
			if isShown {
				productStatus, redirectStatus = http.StatusOK, http.StatusOK
			} else {
				variants = append(variants, product.variant)
			}
			scan("/products/{slug}", "/products/"+product.slug, productStatus)
			scan("/products/{slug}", "/products/"+product.slug+"-en?locale=en", productStatus)
			scan("/slug-redirects/{kind}/{slug}", "/slug-redirects/product/"+product.slug+"-old", redirectStatus)
			if !isShown {
				scan("/products/{id}/safety", "/products/"+product.id+"/safety", http.StatusNotFound)
				scan("/variants/{variantId}/supply", "/variants/"+product.variant+"/supply", http.StatusNotFound)
			}
			for _, text := range []string{product.sku, product.slug, "den ngu"} {
				scan("/search", "/search?limit=50&q="+url.QueryEscape(text), http.StatusOK)
				scan("/search/facets", "/search/facets?q="+url.QueryEscape(text), http.StatusOK)
			}
		}
		scan("/variants/prices", "/variants/prices?ids="+strings.Join(variants, "&ids="), http.StatusOK)
		scan("/slug-redirects/{kind}/{slug}", "/slug-redirects/category/leak-gone", http.StatusNotFound)
		scan("/slug-redirects/{kind}/{slug}", "/slug-redirects/collection/leak-col", http.StatusNotFound)
		for _, kind := range []string{"product", "category", "collection", "tag"} {
			scan("/slugs/{kind}", "/slugs/"+kind, http.StatusOK)
		}
		if status, _ := client.send(http.MethodGet, "/slugs/brand", anonymous, nil); status != http.StatusBadRequest {
			t.Fatalf("loại slug lạ: %d", status)
		}
		var productSlugs []struct{ ID, Locale, Slug string }
		client.get("/slugs/product", anonymous, &productSlugs)
		if !slices.ContainsFunc(productSlugs, func(slug struct{ ID, Locale, Slug string }) bool {
			return slug.ID == shown.id && slug.Locale == "en" && slug.Slug == shown.slug+"-en"
		}) {
			t.Fatalf("sitemap thiếu bản en của sản phẩm published: %+v", productSlugs)
		}

		// Mọi route công khai trong hợp đồng phải được quét: thêm route mới mà quên quét thì test fail.
		spec, err := os.ReadFile(filepath.Join(repositoryRoot(), "contracts", "openapi", "catalog.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range regexp.MustCompile(`(?m)^  (/[^:\s]+):`).FindAllStringSubmatch(string(spec), -1) {
			if !strings.HasPrefix(match[1], "/admin") && !scanned[match[1]] {
				t.Fatalf("route công khai chưa quét: %s", match[1])
			}
		}

		// Trang danh mục (tìm theo categoryId) chỉ có sản phẩm published; giá chỉ trả biến thể đang bán.
		listing, facets := client.search("categoryId=" + category)
		if !slices.Equal(productIDs(listing), []string{shown.id}) || !slices.Equal(facets.Categories, []categoryFacet{{category, 1}}) {
			t.Fatalf("trang danh mục: %+v %+v", listing, facets)
		}
		var prices []struct {
			VariantID string `json:"variantId"`
		}
		client.get("/variants/prices?ids="+strings.Join(variants, "&ids="), anonymous, &prices)
		if len(prices) != 1 || prices[0].VariantID != shown.variant {
			t.Fatalf("giá: %+v", prices)
		}

		secrets := []string{"catalog-files", "files/", "quarantine/", strings.Repeat("d", 64), shown.upload, goneCategory, goneCollection, "leak-gone", "leak-col"}
		for _, product := range hidden {
			secrets = append(secrets, product.id, product.variant, product.slug, product.sku, product.upload)
		}
		for _, response := range responses {
			for _, secret := range secrets {
				if strings.Contains(strings.ToLower(response.body), strings.ToLower(secret)) {
					t.Fatalf("%s lộ %s: %s", response.path, secret, response.body)
				}
			}
		}
	})

	t.Run("slug cũ → slug hiện hành cho sản phẩm published, danh mục, bộ sưu tập; slug hiện hành hoặc không có 404; loại sai 400", func(t *testing.T) {
		client := newClient(t)
		productType := client.create("/admin/product-types", attributeManager, lamp("pub-r-type", false))
		category := client.createCategory("pub-r-cat", "")
		product := client.create("/admin/products", editor, productBody(productType, category, "pub-r", nil))
		if status := client.status(http.MethodPut, "/admin/products/"+product, editor, productBody(productType, category, "pub-r2", nil, client.product(product).Version)); status != http.StatusNoContent {
			t.Fatalf("đổi slug: %d", status)
		}
		redirect := func(path string) (int, string) {
			status, content := client.send(http.MethodGet, "/slug-redirects/"+path, anonymous, nil)
			var body struct{ Locale, Slug string }
			_ = json.Unmarshal(content, &body)
			return status, body.Locale + ":" + body.Slug
		}
		expect := func(path string, wantStatus int, want string) {
			t.Helper()
			if status, got := redirect(path); status != wantStatus || (want != "" && got != want) {
				t.Fatalf("%s: %d %s", path, status, got)
			}
		}
		expect("product/pub-r", http.StatusNotFound, "") // nháp
		client.publish(product)
		expect("product/pub-r", http.StatusOK, "vi:pub-r2")
		expect("product/pub-r-en?locale=en", http.StatusOK, "en:pub-r2-en")
		expect("product/pub-r2", http.StatusNotFound, "")
		expect("product/khong-co", http.StatusNotFound, "")
		expect("bucket/pub-r", http.StatusBadRequest, "")
		if status := client.status(http.MethodGet, "/products/pub-r", anonymous, nil); status != http.StatusNotFound {
			t.Fatalf("slug cũ đọc trực tiếp: %d", status)
		}

		if status := client.status(http.MethodPut, "/admin/categories/"+category, categoryManager, map[string]any{"sortOrder": 0,
			"translations": texts("pub-r-cat2"), "version": client.adminCategory(category).Version}); status != http.StatusNoContent {
			t.Fatalf("đổi slug danh mục: %d", status)
		}
		expect("category/pub-r-cat", http.StatusOK, "vi:pub-r-cat2")
		client.createCategory("pub-r-cat", "") // slug cũ được danh mục khác dùng lại → ưu tiên slug hiện hành
		expect("category/pub-r-cat", http.StatusNotFound, "")

		collection := client.create("/admin/collections", curator, map[string]any{"sortOrder": 0, "translations": texts("pub-r-col")})
		if status := client.status(http.MethodPut, "/admin/collections/"+collection, curator, map[string]any{"sortOrder": 0,
			"translations": texts("pub-r-col2"), "version": client.taxonVersion("collections", collection)}); status != http.StatusNoContent {
			t.Fatalf("đổi slug bộ sưu tập: %d", status)
		}
		expect("collection/pub-r-col", http.StatusOK, "vi:pub-r-col2")
		expect("tag/pub-r-col", http.StatusNotFound, "")
	})

	t.Run("ac237_3 thêm, sửa, vô hiệu biến thể ghi catalog.VariantChanged.v1 vào outbox cùng transaction, khớp JSON Schema", func(t *testing.T) {
		client := newClient(t)
		product := client.variantProduct("ev3")
		variant := client.mustAddVariant(product, "EV3-USB", "usb", nil)
		if client.setActive(product, variant, false) != http.StatusNoContent {
			t.Fatal("vô hiệu")
		}
		payloads := pgtest.Scalar[[]string](t, migratorConnectionString, fmt.Sprintf(
			"SELECT COALESCE(array_agg(payload::text ORDER BY id), '{}') FROM outbox WHERE type = 'catalog.VariantChanged.v1' AND payload->>'variantId' = '%s'", variant))
		if len(payloads) != 2 {
			t.Fatalf("số sự kiện: %v", payloads)
		}
		schema := eventSchema(t, "catalog.VariantChanged.v1.json")
		for _, payload := range payloads {
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(payload))
			if err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(instance); err != nil {
				t.Fatalf("%s: %v", payload, err)
			}
		}
		var last struct {
			ProductID   string `json:"productId"`
			SKU         string `json:"sku"`
			Active      bool   `json:"active"`
			WeightGrams int32  `json:"weightGrams"`
		}
		if err := json.Unmarshal([]byte(payloads[1]), &last); err != nil || last.Active || last.ProductID != product || last.SKU != "EV3-USB" || last.WeightGrams != 250 {
			t.Fatalf("sự kiện vô hiệu: %s", payloads[1])
		}
	})
}

func sortedKeys(object map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// eventSchema nạp JSON Schema contracts/events/<name> ở gốc repo.
func eventSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot(), "contracts", "events", name))
	if err != nil {
		t.Fatal(err)
	}
	document, err := jsonschema.UnmarshalJSON(strings.NewReader(string(content)))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	address := "https://minibox.vn/contracts/events/" + name
	if err := compiler.AddResource(address, document); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile(address)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// localization.LocaleChanged.v1 qua inbox cập nhật bản sao locale đúng một lần; sự kiện sai dạng bị bỏ (không retry tới dead-letter).
func TestLocaleChangedCapNhatBanSaoLocale(t *testing.T) {
	migratorConnectionString, appConnectionString := pgtest.ServiceDB(t, adminConnectionString, serviceName)
	if err := migrate.Migrate(context.Background(), migratorConnectionString, serviceName, database.Scripts); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), appConnectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	receiver := inbox.NewConsumer("", localeQueue, []string{localization.LocaleChangedType}, uow.New(pool), consumer.LocaleChanged(newLocales(pool)))
	deliver := func(id string, event localization.LocaleChangedV1) bool {
		body, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		duplicate, err := receiver.Handle(context.Background(), inbox.Delivery{MessageID: id, Type: localization.LocaleChangedType, Body: body})
		if err != nil {
			t.Fatalf("xử lý %s: %v", id, err)
		}
		return duplicate
	}
	english := "en"
	messageID := uuid.NewString()
	if deliver(messageID, localization.LocaleChangedV1{Code: "ja", Name: "日本語", Enabled: true, SortOrder: 3, FallbackCode: &english}) {
		t.Fatal("lần đầu bị coi là trùng")
	}
	row := func() string {
		return pgtest.Scalar[string](t, migratorConnectionString,
			"SELECT name || '|' || enabled || '|' || sort_order || '|' || COALESCE(fallback_code, '') FROM locale_replica WHERE code = 'ja'")
	}
	if got := row(); got != "日本語|true|3|en" {
		t.Fatalf("bản sao: %s", got)
	}
	if !deliver(messageID, localization.LocaleChangedV1{Code: "ja", Name: "khác", Enabled: false}) || row() != "日本語|true|3|en" {
		t.Fatal("message trùng bị xử lý lại")
	}
	if deliver(uuid.NewString(), localization.LocaleChangedV1{Code: "ja", Name: "Nihongo", Enabled: false, SortOrder: 4}) || row() != "Nihongo|false|4|" {
		t.Fatalf("ghi đè: %s", row())
	}
	deliver(uuid.NewString(), localization.LocaleChangedV1{Code: "EN!", Name: "x", Enabled: true})
	if count := pgtest.Scalar[int64](t, migratorConnectionString, "SELECT count(*) FROM locale_replica WHERE code = 'EN!'"); count != 0 {
		t.Fatal("ghi locale sai dạng")
	}
}
