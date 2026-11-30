package httpx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"minibox/pkg/apperr"
)

func TestProblemOf(t *testing.T) {
	for _, testCase := range []struct {
		kind   apperr.Kind
		status int
	}{
		{apperr.Validation, 400}, {apperr.Unauthorized, 401}, {apperr.StepUpRequired, 401}, {apperr.Forbidden, 403},
		{apperr.NotFound, 404}, {apperr.Conflict, 409}, {apperr.Failure, 422}, {"loại lạ", 422},
	} {
		problem := ProblemOf(fmt.Errorf("bọc: %w", apperr.New(testCase.kind, "demo.code", "chi tiết")))
		if problem.Status != testCase.status || problem.Code != "demo.code" || problem.Title != "demo.code" ||
			problem.Type != "urn:minibox:error:demo.code" || problem.Detail != "chi tiết" {
			t.Errorf("%s: %+v", testCase.kind, problem)
		}
	}
	if problem := ProblemOf(errors.New("pq: password authentication failed")); problem.Status != 500 || problem.Detail != "" || problem.Code != InternalErrorCode {
		t.Errorf("lỗi lạ phải thành 500 không lộ chi tiết: %+v", problem)
	}
}

func TestWriteProblem(t *testing.T) {
	recorder := httptest.NewRecorder()
	WriteProblem(recorder, httptest.NewRequest("GET", "/", nil), apperr.New(apperr.StepUpRequired, "step_up_required", "Cần xác thực lại"))
	if recorder.Code != 401 || recorder.Header().Get("Content-Type") != "application/problem+json" ||
		!strings.Contains(recorder.Header().Get("WWW-Authenticate"), "insufficient_user_authentication") ||
		!strings.Contains(recorder.Body.String(), `"code":"step_up_required"`) {
		t.Fatalf("%d %v %s", recorder.Code, recorder.Header(), recorder.Body)
	}

	recorder = httptest.NewRecorder()
	WriteProblem(recorder, httptest.NewRequest("GET", "/", nil), errors.New("bí mật hạ tầng"))
	if recorder.Code != 500 || strings.Contains(recorder.Body.String(), "bí mật") || recorder.Header().Get("WWW-Authenticate") != "" {
		t.Fatalf("%d %s", recorder.Code, recorder.Body)
	}
}

func TestGuard(t *testing.T) {
	denied := apperr.New(apperr.Forbidden, "auth.forbidden", "Không có quyền")
	reached := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })

	recorder := httptest.NewRecorder()
	Guard(func(context.Context) error { return denied })(next).ServeHTTP(recorder, httptest.NewRequest("POST", "/", nil))
	if recorder.Code != 403 || reached {
		t.Fatalf("check lỗi phải chặn: %d %v", recorder.Code, reached)
	}
	recorder = httptest.NewRecorder()
	Guard(func(context.Context) error { return nil })(next).ServeHTTP(recorder, httptest.NewRequest("POST", "/", nil))
	if recorder.Code != 200 || !reached {
		t.Fatal("check qua phải đi tiếp")
	}
}

func TestRecover(t *testing.T) {
	recorder := httptest.NewRecorder()
	Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("nổ") })).ServeHTTP(recorder, httptest.NewRequest("GET", "/", nil))
	if recorder.Code != 500 || strings.Contains(recorder.Body.String(), "nổ") {
		t.Fatalf("%d %s", recorder.Code, recorder.Body)
	}
}

func TestHealth(t *testing.T) {
	databaseDown := false
	mux := http.NewServeMux()
	Health(mux, map[string]ReadinessCheck{"db": func(context.Context) error {
		if databaseDown {
			return errors.New("mất kết nối")
		}
		return nil
	}})
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest("GET", path, nil))
		return recorder
	}
	if get("/health/live").Code != 200 || get("/health/ready").Code != 200 {
		t.Fatal("phải 200 khi khoẻ")
	}
	databaseDown = true
	if response := get("/health/ready"); response.Code != 503 || !strings.Contains(response.Body.String(), `"db":"down"`) || strings.Contains(response.Body.String(), "mất kết nối") {
		t.Fatalf("%d %s", response.Code, response.Body)
	}
	if get("/health/live").Code != 200 {
		t.Fatal("live không phụ thuộc DB")
	}
}
