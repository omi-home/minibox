package idempotency

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"minibox/internal/pgtest"
	"minibox/pkg/uow"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

// tables gồm bảng idempotency_key giống của các service và bảng item cho handler mẫu.
const tables = `CREATE TABLE idempotency_key (key text PRIMARY KEY, request_hash text NOT NULL, response jsonb, created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE item (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name text NOT NULL)`

const validKey = "khoa-thu-0123456789"

type testServer struct {
	connectionString string
	handlerCalls     atomic.Int32
	mux              *http.ServeMux
}

// newTestServer dựng route POST /items: handler ghi item qua unitOfWork.Do (cùng transaction với khoá);
// name "loi" → 400 sau khi đã ghi.
func newTestServer(t *testing.T) *testServer {
	server := &testServer{connectionString: pgtest.DB(t, adminConnectionString, tables), mux: http.NewServeMux()}
	pool, err := pgxpool.New(context.Background(), server.connectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	unitOfWork := uow.New(pool)
	server.mux.Handle("POST /items", Middleware(unitOfWork)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.handlerCalls.Add(1)
		name := r.URL.Query().Get("name")
		var id int64
		err := unitOfWork.Do(r.Context(), func(ctx context.Context) error {
			time.Sleep(100 * time.Millisecond) // cửa sổ cho request trùng song song
			tx, _ := uow.Tx(ctx)
			return tx.QueryRow(ctx, "INSERT INTO item (name) VALUES ($1) RETURNING id", name).Scan(&id)
		})
		if err != nil || name == "loi" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"id":%d}`, id)
	})))
	return server
}

func (server *testServer) post(name, idempotencyKey, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest("POST", "/items?name="+name, strings.NewReader(body))
	if idempotencyKey != "" {
		request.Header.Set(HeaderName, idempotencyKey)
	}
	recorder := httptest.NewRecorder()
	server.mux.ServeHTTP(recorder, request)
	return recorder
}

func (server *testServer) count(t *testing.T, table string) int64 {
	return pgtest.Scalar[int64](t, server.connectionString, "SELECT count(*) FROM "+table)
}

func Test_ac187_5_lap_lai_nhan_ket_qua_lan_dau(t *testing.T) {
	server := newTestServer(t)
	first := server.post("rau", validKey, "{}")
	again := server.post("rau", validKey, "{}")
	if first.Code != 201 || again.Code != 201 || again.Body.String() != first.Body.String() || again.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("%d %s / %d %s", first.Code, first.Body, again.Code, again.Body)
	}
	if server.handlerCalls.Load() != 1 || server.count(t, "item") != 1 {
		t.Fatal("handler chỉ được chạy một lần")
	}
}

func TestCungKhoaKhacNoiDungTra409(t *testing.T) {
	server := newTestServer(t)
	server.post("rau", validKey, "{}")
	if response := server.post("cu", validKey, "{}"); response.Code != 409 || !strings.Contains(response.Body.String(), "Idempotency.KeyReused") {
		t.Fatalf("khác URL: %d %s", response.Code, response.Body)
	}
	if response := server.post("rau", validKey, `{"x":1}`); response.Code != 409 {
		t.Fatalf("khác body: %d", response.Code)
	}
}

func TestHandlerLoiThiRollbackVaChoGuiLai(t *testing.T) {
	server := newTestServer(t)
	if response := server.post("loi", validKey, "{}"); response.Code != 400 {
		t.Fatalf("%d", response.Code)
	}
	if server.count(t, "item")+server.count(t, "idempotency_key") != 0 {
		t.Fatal("dữ liệu và khoá phải rollback khi handler lỗi")
	}
	if response := server.post("loi", validKey, "{}"); response.Code != 400 || server.handlerCalls.Load() != 2 {
		t.Fatal("gửi lại sau lỗi phải chạy lại handler")
	}
}

func Test_ac187_5_trung_song_song_chi_chay_mot_lan(t *testing.T) {
	server := newTestServer(t)
	var waitGroup sync.WaitGroup
	responses := make([]*httptest.ResponseRecorder, 5)
	for i := range responses {
		waitGroup.Go(func() { responses[i] = server.post("rau", validKey, "{}") })
	}
	waitGroup.Wait()
	for _, response := range responses {
		if response.Code != 201 || response.Body.String() != responses[0].Body.String() {
			t.Fatalf("%d %s vs %s", response.Code, response.Body, responses[0].Body)
		}
	}
	if server.handlerCalls.Load() != 1 || server.count(t, "item") != 1 {
		t.Fatalf("handler chạy %d lần", server.handlerCalls.Load())
	}
}

func TestKhoaHoacBodyKhongHopLe(t *testing.T) {
	server := newTestServer(t)
	for _, invalidKey := range []string{"", "ngan", "co khoang trang 123456", strings.Repeat("a", 129)} {
		if response := server.post("rau", invalidKey, "{}"); response.Code != 400 || !strings.Contains(response.Body.String(), "Idempotency.InvalidKey") {
			t.Errorf("%q: %d", invalidKey, response.Code)
		}
	}
	if response := server.post("rau", validKey, strings.Repeat("x", MaxBodyBytes+1)); response.Code != 400 {
		t.Errorf("body quá lớn: %d", response.Code)
	}
	if server.handlerCalls.Load() != 0 {
		t.Fatal("handler không được chạy")
	}
}
