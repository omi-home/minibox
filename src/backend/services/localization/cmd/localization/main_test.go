package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/santhosh-tekuri/jsonschema/v6"

	database "minibox/database/schemas/localization"
	"minibox/internal/pgtest"
	"minibox/pkg/currentuser"
	"minibox/pkg/migrate"
	"minibox/services/localization/contracts"
	"minibox/services/localization/internal/app"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

// testUserHeader giả lập authn trong test: giá trị là danh sách quyền ở phạm vi "*" (phân tách dấu phẩy) của nhân viên đã MFA.
const testUserHeader = "X-Test-Permissions"

func fakeAuthenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if permissions := r.Header.Get(testUserHeader); permissions != "" {
			user := currentuser.User{ID: "staff-1", Kind: "staff", AuthenticationMethods: []string{"pwd", "mfa"},
				Permissions: map[string][]string{"*": strings.Split(permissions, ",")}}
			r = r.WithContext(currentuser.With(r.Context(), user))
		}
		next.ServeHTTP(w, r)
	})
}

const (
	administrator = app.PermissionMessageManage + "," + app.PermissionMessagePublish + "," + app.PermissionLocaleManage
	anonymous     = ""
)

type apiClient struct {
	t      *testing.T
	server *httptest.Server
}

// send gửi request (route ghi tự kèm Idempotency-Key mới) và trả response cùng thân đã đọc.
func (client apiClient) send(method, path, permissions, body string, headers ...string) (*http.Response, []byte) {
	client.t.Helper()
	request, err := http.NewRequest(method, client.server.URL+path, strings.NewReader(body))
	if err != nil {
		client.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if permissions != "" {
		request.Header.Set(testUserHeader, permissions)
	}
	if method != http.MethodGet {
		request.Header.Set("Idempotency-Key", uuid.NewString())
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		client.t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		client.t.Fatal(err)
	}
	return response, content
}

func (client apiClient) status(method, path, permissions, body string) int {
	client.t.Helper()
	response, _ := client.send(method, path, permissions, body)
	return response.StatusCode
}

// get đọc JSON của GET path vào target, yêu cầu 200.
func (client apiClient) get(path, permissions string, target any) {
	client.t.Helper()
	response, content := client.send(http.MethodGet, path, permissions, "")
	if response.StatusCode != http.StatusOK {
		client.t.Fatalf("GET %s: %d %s", path, response.StatusCode, content)
	}
	if err := json.Unmarshal(content, target); err != nil {
		client.t.Fatalf("GET %s: %v", path, err)
	}
}

func (client apiClient) saveDraft(namespace, key, locale, text string, version any, permissions string) int {
	client.t.Helper()
	body, err := json.Marshal(map[string]any{"text": text, "version": version})
	if err != nil {
		client.t.Fatal(err)
	}
	return client.status(http.MethodPut, "/admin/messages/"+namespace+"/"+key+"/"+locale, permissions, string(body))
}

func (client apiClient) publish(namespace, locale string) int {
	client.t.Helper()
	var result struct{ Published int }
	response, content := client.send(http.MethodPost, "/admin/messages/"+namespace+"/"+locale+"/publish", administrator, "")
	if response.StatusCode != http.StatusOK || json.Unmarshal(content, &result) != nil {
		client.t.Fatalf("publish %s/%s: %d %s", namespace, locale, response.StatusCode, content)
	}
	return result.Published
}

type publishedMessages struct {
	Locale, Namespace string
	Messages          map[string]string
}

type localeDTO struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	FallbackCode *string `json:"fallbackCode"`
	Enabled      bool    `json:"enabled"`
	Version      int64   `json:"version"`
}

// execute chạy sql bằng connectionString và trả lỗi (không làm test fail) để kiểm ràng buộc DB.
func execute(connectionString, sql string) error {
	connection, err := pgx.Connect(context.Background(), connectionString)
	if err != nil {
		return err
	}
	defer connection.Close(context.Background())
	_, err = connection.Exec(context.Background(), sql)
	return err
}

// eventSchema nạp JSON Schema contracts/events/<name> ở gốc repo.
func eventSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	content, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", "..", "..", "contracts", "events", name))
	if err != nil {
		t.Fatal(err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	url := "https://minibox.vn/contracts/events/" + name
	if err := compiler.AddResource(url, document); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile(url)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func validate(t *testing.T, schema *jsonschema.Schema, payload string) error {
	t.Helper()
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(instance)
}

// Service localization đi trọn đường trên DB đã bootstrap + migrate với role thật (port từ ApiHostTests và EventContractTests
// của bản .NET): API công khai, quản trị chuỗi và locale, ràng buộc DB, audit và sự kiện trong outbox khớp JSON Schema.
func TestLocalizationDiTronDuong(t *testing.T) {
	migratorConnectionString, appConnectionString := pgtest.ServiceDB(t, adminConnectionString, serviceName)
	for range 2 { // chạy lại lần hai không đổi gì
		if err := migrate.Migrate(context.Background(), migratorConnectionString, serviceName, database.Scripts); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := pgxpool.New(context.Background(), appConnectionString)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	handler, err := newAPI(pool, fakeAuthenticate)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	client := apiClient{t: t, server: server}

	t.Run("GET /locales công khai trả locale seed vi rồi en, en rơi về vi", func(t *testing.T) {
		var locales []localeDTO
		client.get("/locales", anonymous, &locales)
		if len(locales) != 2 || locales[0].Code != "vi" || locales[0].FallbackCode != nil || locales[1].Code != "en" || *locales[1].FallbackCode != "vi" {
			t.Fatalf("locales = %+v", locales)
		}
	})

	t.Run("GET /currencies công khai: tỷ giá mới nhất không ở tương lai, VND = 1, chưa có tỷ giá là null", func(t *testing.T) {
		pgtest.Exec(t, migratorConnectionString, `
			INSERT INTO currency (code, name, symbol, minor_unit, enabled, sort_order) VALUES
			  ('USD', 'US Dollar', '$', 2, true, 1), ('JPY', 'Yen', '¥', 0, true, 2), ('EUR', 'Euro', '€', 2, false, 3);
			INSERT INTO exchange_rate (id, currency_code, vnd_per_unit, effective_at, actor) VALUES
			  (gen_random_uuid(), 'USD', 25000, now() - interval '2 day', 'system'),
			  (gen_random_uuid(), 'USD', 26000.5, now() - interval '1 day', 'system'),
			  (gen_random_uuid(), 'USD', 99999, now() + interval '1 day', 'system'),
			  (gen_random_uuid(), 'EUR', 28000, now() - interval '1 day', 'system')`)
		var currencies []struct {
			Code, Symbol    string
			MinorUnit       int
			VndPerUnit      *float64
			RateEffectiveAt *string
		}
		client.get("/currencies", anonymous, &currencies)
		codes := []string{}
		for _, currency := range currencies {
			codes = append(codes, currency.Code)
		}
		if !slices.Equal(codes, []string{"VND", "USD", "JPY"}) || *currencies[0].VndPerUnit != 1 || currencies[0].RateEffectiveAt != nil ||
			currencies[1].Symbol != "$" || currencies[1].MinorUnit != 2 || *currencies[1].VndPerUnit != 26000.5 || currencies[2].VndPerUnit != nil {
			t.Fatalf("currencies = %+v", currencies)
		}
	})

	t.Run("ràng buộc DB chặn dữ liệu sai", func(t *testing.T) {
		for _, sql := range []string{
			"INSERT INTO locale (code, name) VALUES ('VI_vn', 'x')",
			"INSERT INTO locale (code, name, fallback_code) VALUES ('ja', 'x', 'ja')",
			"INSERT INTO locale (code, name, fallback_code) VALUES ('ja', 'x', 'ko')",
			"INSERT INTO currency (code, name, symbol, minor_unit) VALUES ('usd', 'x', '$', 2)",
			"INSERT INTO exchange_rate (id, currency_code, vnd_per_unit, effective_at, actor) VALUES (gen_random_uuid(), 'VND', 1, now(), 's')",
			"INSERT INTO exchange_rate (id, currency_code, vnd_per_unit, effective_at, actor) VALUES (gen_random_uuid(), 'USD', 0, now(), 's')",
			"INSERT INTO ui_message (id, namespace, key, locale_code, draft_text) VALUES (gen_random_uuid(), 'db', 'k', 'vi', 'a'), (gen_random_uuid(), 'db', 'k', 'vi', 'b')",
			"INSERT INTO ui_message (id, namespace, key, locale_code, draft_text, published_text) VALUES (gen_random_uuid(), 'db', 'k', 'vi', 'a', 'a')",
			"INSERT INTO ui_message (id, namespace, key, locale_code, draft_text) VALUES (gen_random_uuid(), 'db', 'k', 'xx', 'a')",
		} {
			if err := execute(appConnectionString, sql); err == nil {
				t.Errorf("phải bị chặn: %s", sql)
			}
		}
	})

	t.Run("bản nháp chưa công khai; xuất bản rồi GET công khai trả chuỗi theo locale, key thiếu rơi về vi", func(t *testing.T) {
		for _, draft := range [][3]string{{"cart.title", "vi", "Giỏ hàng"}, {"cart.empty", "vi", "Giỏ trống"}, {"cart.title", "en", "Cart"}} {
			if status := client.saveDraft("demo", draft[0], draft[1], draft[2], nil, administrator); status != http.StatusNoContent {
				t.Fatalf("lưu nháp %v: %d", draft, status)
			}
		}
		var english publishedMessages
		if client.get("/messages/en/demo", anonymous, &english); len(english.Messages) != 0 {
			t.Fatalf("nháp không được công khai: %v", english.Messages)
		}
		if published := []int{client.publish("demo", "vi"), client.publish("demo", "en"), client.publish("demo", "en")}; !slices.Equal(published, []int{2, 1, 0}) {
			t.Fatalf("số chuỗi xuất bản = %v", published)
		}
		client.get("/messages/en/demo", anonymous, &english)
		if english.Locale != "en" || english.Namespace != "demo" || len(english.Messages) != 2 ||
			english.Messages["cart.title"] != "Cart" || english.Messages["cart.empty"] != "Giỏ trống" {
			t.Fatalf("en = %+v", english)
		}
		if count := pgtest.Scalar[int64](t, migratorConnectionString,
			"SELECT count(*) FROM audit_log WHERE action = 'UiMessagePublished' AND payload->>'localeCode' = 'en' AND actor = 'staff-1'"); count != 1 {
			t.Fatalf("audit UiMessagePublished en = %d", count)
		}
	})

	t.Run("GET công khai có ETag: If-None-Match trùng → 304; xuất bản mới đổi ETag", func(t *testing.T) {
		client.saveDraft("common", "ok", "vi", "Đồng ý", nil, administrator)
		client.publish("common", "vi")
		first, _ := client.send(http.MethodGet, "/messages/vi/common", anonymous, "")
		etag := first.Header.Get("ETag")
		if !strings.HasPrefix(etag, `"`) || first.Header.Get("Cache-Control") != "no-cache" {
			t.Fatalf("ETag %q, Cache-Control %q", etag, first.Header.Get("Cache-Control"))
		}
		if again, content := client.send(http.MethodGet, "/messages/vi/common", anonymous, "", "If-None-Match", etag); again.StatusCode != http.StatusNotModified || len(content) != 0 {
			t.Fatalf("If-None-Match trùng: %d %s", again.StatusCode, content)
		}
		var current []localeDTO
		client.get("/admin/messages?namespace=common&locale=vi", administrator, &current)
		if len(current) != 1 {
			t.Fatalf("admin messages = %+v", current)
		}
		if status := client.saveDraft("common", "ok", "vi", "OK", current[0].Version, administrator); status != http.StatusNoContent {
			t.Fatalf("sửa nháp: %d", status)
		}
		client.publish("common", "vi")
		if changed, _ := client.send(http.MethodGet, "/messages/vi/common", anonymous, "", "If-None-Match", etag); changed.StatusCode != http.StatusOK || changed.Header.Get("ETag") == etag {
			t.Fatalf("sau xuất bản: %d ETag %q", changed.StatusCode, changed.Header.Get("ETag"))
		}
	})

	t.Run("GET công khai: locale tắt hoặc không có → 404, namespace sai dạng → 400", func(t *testing.T) {
		pgtest.Exec(t, migratorConnectionString, "INSERT INTO locale (code, name) VALUES ('ko', '한국어')")
		for path, want := range map[string]int{"/messages/ko/shop": http.StatusNotFound, "/messages/fr/shop": http.StatusNotFound, "/messages/vi/SHOP": http.StatusBadRequest} {
			if status := client.status(http.MethodGet, path, anonymous, ""); status != want {
				t.Errorf("%s: %d, muốn %d", path, status, want)
			}
		}
	})

	t.Run("API quản trị chuỗi: 401, 403, thiếu/cũ version 409, version cho chuỗi chưa có 404, quá 10000 ký tự 400", func(t *testing.T) {
		type testCase struct {
			name   string
			status func() int
			want   int
		}
		for _, testCase := range []testCase{
			{"ẩn danh", func() int { return client.status(http.MethodGet, "/admin/messages?namespace=shop", anonymous, "") }, http.StatusUnauthorized},
			{"thiếu quyền sửa", func() int { return client.saveDraft("shop", "k", "vi", "x", nil, app.PermissionLocaleManage) }, http.StatusForbidden},
			{"thiếu quyền xuất bản", func() int {
				return client.status(http.MethodPost, "/admin/messages/shop/vi/publish", app.PermissionMessageManage, "")
			}, http.StatusForbidden},
			{"tạo", func() int { return client.saveDraft("shop", "k", "vi", "x", nil, administrator) }, http.StatusNoContent},
			{"sửa thiếu version", func() int { return client.saveDraft("shop", "k", "vi", "y", nil, administrator) }, http.StatusConflict},
			{"sửa version cũ", func() int { return client.saveDraft("shop", "k", "vi", "y", 7, administrator) }, http.StatusConflict},
			{"version cho chuỗi chưa có", func() int { return client.saveDraft("shop", "k2", "vi", "y", 0, administrator) }, http.StatusNotFound},
			{"quá 10000 ký tự", func() int { return client.saveDraft("shop", "k3", "vi", strings.Repeat("a", 10001), nil, administrator) }, http.StatusBadRequest},
			{"locale không có", func() int { return client.saveDraft("shop", "k", "fr", "x", nil, administrator) }, http.StatusNotFound},
		} {
			if status := testCase.status(); status != testCase.want {
				t.Errorf("%s: %d, muốn %d", testCase.name, status, testCase.want)
			}
		}
	})

	t.Run("quản trị locale: thêm (tắt), bật, fallback; vòng 400, tắt vi 422, sai version 409", func(t *testing.T) {
		if status := client.status(http.MethodPost, "/admin/locales", administrator, `{"code":"ja","name":"日本語","sortOrder":2,"fallbackCode":"en"}`); status != http.StatusNoContent {
			t.Fatalf("thêm ja: %d", status)
		}
		if status := client.status(http.MethodPost, "/admin/locales", administrator, `{"code":"ja","name":"x","sortOrder":2,"fallbackCode":null}`); status != http.StatusConflict {
			t.Fatalf("thêm trùng: %d", status)
		}
		if status := client.status(http.MethodPost, "/admin/locales", administrator, `{"code":"th","name":"x","sortOrder":3,"fallbackCode":"fr"}`); status != http.StatusBadRequest {
			t.Fatalf("fallback không có: %d", status)
		}
		var all []localeDTO
		client.get("/admin/locales", administrator, &all)
		versions := map[string]int64{}
		for _, locale := range all {
			versions[locale.Code] = locale.Version
			if locale.Code == "ja" && locale.Enabled {
				t.Fatal("locale mới phải tắt")
			}
		}
		updateJapanese := `{"name":"日本語","enabled":true,"sortOrder":2,"fallbackCode":"en","version":` + jsonNumber(versions["ja"]) + `}`
		if status := client.status(http.MethodPut, "/admin/locales/ja", administrator, updateJapanese); status != http.StatusNoContent {
			t.Fatalf("bật ja: %d", status)
		}
		if status := client.status(http.MethodPut, "/admin/locales/ja", administrator, updateJapanese); status != http.StatusConflict {
			t.Fatalf("version cũ: %d", status)
		}
		cycle := `{"name":"English","enabled":true,"sortOrder":1,"fallbackCode":"ja","version":` + jsonNumber(versions["en"]) + `}`
		if status := client.status(http.MethodPut, "/admin/locales/en", administrator, cycle); status != http.StatusBadRequest {
			t.Fatalf("vòng fallback: %d", status)
		}
		if status := client.status(http.MethodPut, "/admin/locales/vi", administrator, `{"name":"Tiếng Việt","enabled":false,"sortOrder":0,"fallbackCode":null,"version":0}`); status != http.StatusUnprocessableEntity {
			t.Fatalf("tắt vi: %d", status)
		}
		var enabled []localeDTO
		client.get("/locales", anonymous, &enabled)
		if !slices.ContainsFunc(enabled, func(locale localeDTO) bool { return locale.Code == "ja" }) {
			t.Fatalf("ja phải hiện sau khi bật: %+v", enabled)
		}
		if count := pgtest.Scalar[int64](t, migratorConnectionString, "SELECT count(*) FROM audit_log WHERE action = 'LocaleChanged' AND aggregate_id = 'ja'"); count != 2 {
			t.Fatalf("audit LocaleChanged ja = %d", count)
		}
		if status := client.status(http.MethodGet, "/admin/locales", app.PermissionMessageManage, ""); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền locale: %d", status)
		}
	})

	t.Run("sự kiện trong outbox khớp JSON Schema v1, MessagesPublished không mang nội dung chuỗi", func(t *testing.T) {
		localeSchema, publishedSchema := eventSchema(t, contracts.LocaleChangedType+".json"), eventSchema(t, contracts.MessagesPublishedType+".json")
		rows, err := pool.Query(context.Background(), "SELECT type, payload::text FROM outbox ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		type message struct{ Type, Payload string }
		messages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[message])
		if err != nil {
			t.Fatal(err)
		}
		schemas := map[string]*jsonschema.Schema{contracts.LocaleChangedType: localeSchema, contracts.MessagesPublishedType: publishedSchema}
		var demoEnglish, japaneseCreated bool
		for _, message := range messages {
			if err := validate(t, schemas[message.Type], message.Payload); err != nil {
				t.Errorf("%s %s: %v", message.Type, message.Payload, err)
			}
			demoEnglish = demoEnglish || message.Payload == `{"keys": ["cart.title"], "locale": "en", "namespace": "demo"}`
			japaneseCreated = japaneseCreated ||
				message.Payload == `{"code": "ja", "name": "日本語", "enabled": false, "sortOrder": 2, "fallbackCode": "en"}`
			if strings.Contains(message.Payload, "Giỏ") {
				t.Errorf("sự kiện không được mang nội dung chuỗi: %s", message.Payload)
			}
		}
		if !demoEnglish || !japaneseCreated {
			t.Fatalf("thiếu sự kiện mong đợi trong outbox: %+v", messages)
		}
		for _, drift := range []struct {
			schema  *jsonschema.Schema
			payload string
		}{
			{publishedSchema, `{"locale":"en","namespace":"shop","keys":[]}`},
			{publishedSchema, `{"locale":"EN","namespace":"shop","keys":["a"]}`},
			{publishedSchema, `{"locale":"en","namespace":"shop","keys":["a"],"text":"x"}`},
			{localeSchema, `{"code":"ja","name":"x","sortOrder":1}`},
		} {
			if validate(t, drift.schema, drift.payload) == nil {
				t.Errorf("schema phải chặn %s", drift.payload)
			}
		}
	})
}

func jsonNumber(value int64) string {
	content, _ := json.Marshal(value)
	return string(content)
}
