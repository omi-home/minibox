package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"minibox/internal/pgtest"
	"minibox/pkg/currentuser"
	"minibox/pkg/migrate"
	database "minibox/templates/service/database"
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

type apiClient struct {
	t      *testing.T
	server *httptest.Server
}

func (client apiClient) do(method, path, permissions, idempotencyKey, body string) (int, map[string]any) {
	client.t.Helper()
	request, err := http.NewRequest(method, client.server.URL+path, strings.NewReader(body))
	if err != nil {
		client.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if permissions != "" {
		request.Header.Set(testUserHeader, permissions)
	}
	if idempotencyKey != "" {
		request.Header.Set("Idempotency-Key", idempotencyKey)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		client.t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	var decoded map[string]any
	_ = json.Unmarshal(content, &decoded)
	return response.StatusCode, decoded
}

// Mẫu sample đi trọn đường trên DB đã bootstrap + migrate với role thật: route OpenAPI → guard → validate → idempotency
// → handler api → command app → uow.Do → repository sqlc → outbox + audit; query → read sqlc.
func Test_ac455_1_ac187_1_ac187_4_sample_di_tron_duong(t *testing.T) {
	migratorConnectionString, appConnectionString := pgtest.ServiceDB(t, adminConnectionString, serviceName)
	if err := migrate.Migrate(context.Background(), migratorConnectionString, serviceName, database.Scripts); err != nil {
		t.Fatal(err)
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
	const writer, reader = "sample.read,sample.write", "sample.read"

	status, created := client.do("POST", "/samples", writer, "create-key-0000001", `{"name":"  Hộp quà  "}`)
	if status != http.StatusCreated || created["id"] == nil {
		t.Fatalf("tạo: %d %v", status, created)
	}
	id := created["id"].(string)
	if status, replayed := client.do("POST", "/samples", writer, "create-key-0000001", `{"name":"  Hộp quà  "}`); status != http.StatusCreated || replayed["id"] != id {
		t.Fatalf("lặp Idempotency-Key phải trả kết quả cũ: %d %v", status, replayed)
	}

	if status, sample := client.do("GET", "/samples/"+id, reader, "", ""); status != http.StatusOK || sample["name"] != "Hộp quà" || sample["version"] != 1.0 {
		t.Fatalf("đọc: %d %v", status, sample)
	}
	if status, _ := client.do("PUT", "/samples/"+id+"/name", writer, "rename-key-000001", `{"name":"Hộp mới","version":1}`); status != http.StatusNoContent {
		t.Fatalf("đổi tên: %d", status)
	}
	if status, problem := client.do("PUT", "/samples/"+id+"/name", writer, "rename-key-000002", `{"name":"Hộp cũ","version":1}`); status != http.StatusConflict || problem["code"] != "sample.version_conflict" {
		t.Fatalf("version cũ phải 409: %d %v", status, problem)
	}

	type rejection struct {
		name, method, path, permissions, key, body, code string
		status                                           int
	}
	for _, testCase := range []rejection{
		{"ẩn danh", "GET", "/samples/" + id, "", "", "", "auth.unauthenticated", http.StatusUnauthorized},
		{"thiếu quyền ghi", "POST", "/samples", reader, "create-key-0000002", `{"name":"x"}`, "auth.forbidden", http.StatusForbidden},
		{"thiếu Idempotency-Key", "POST", "/samples", writer, "", `{"name":"x"}`, "", http.StatusBadRequest},
		{"body lệch hợp đồng", "POST", "/samples", writer, "create-key-0000003", `{"name":"x","extra":1}`, "request.invalid", http.StatusBadRequest},
		{"tên toàn khoảng trắng", "POST", "/samples", writer, "create-key-0000004", `{"name":"   "}`, "sample.name_invalid", http.StatusBadRequest},
		{"không có sample", "GET", "/samples/0197a8c4-0000-7000-8000-000000000000", reader, "", "", "sample.not_found", http.StatusNotFound},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			status, problem := client.do(testCase.method, testCase.path, testCase.permissions, testCase.key, testCase.body)
			if status != testCase.status || testCase.code != "" && problem["code"] != testCase.code {
				t.Fatalf("muốn %d %s, có %d %v", testCase.status, testCase.code, status, problem)
			}
		})
	}

	state := pgtest.Scalar[string](t, migratorConnectionString, `SELECT
		(SELECT string_agg(type, ',') FROM outbox) || ' | ' ||
		(SELECT string_agg(action || ':' || actor, ',' ORDER BY occurred_at) FROM audit_log) || ' | ' ||
		(SELECT name || ':v' || version FROM sample)`)
	if state != "sample.SampleCreated.v1 | SampleCreated:staff-1,SampleRenamed:staff-1 | Hộp mới:v2" {
		t.Fatalf("outbox | audit | sample = %q", state)
	}
}
