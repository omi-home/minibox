// Package httpx gom phần HTTP dùng chung của service, BFF và gateway (spec §5.3, §6.5): ánh xạ lỗi sang
// ProblemDetails RFC 9457, middleware recover và guard, health check.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"minibox/pkg/apperr"
)

// ProblemTypePrefix là tiền tố trường type của ProblemDetails; type = ProblemTypePrefix + mã lỗi, ổn định giữa các phiên bản.
const ProblemTypePrefix = "urn:minibox:error:"

// InternalErrorCode là mã của lỗi không phải *apperr.Error (lỗi hạ tầng, bug).
const InternalErrorCode = "internal"

// Problem là body application/problem+json theo RFC 9457. Code lặp lại Title để client cũ đọc trường "code".
type Problem struct {
	Type    string   `json:"type"`
	Title   string   `json:"title"`
	Status  int      `json:"status"`
	Detail  string   `json:"detail,omitempty"`
	Code    string   `json:"code"`
	Details []string `json:"details,omitempty"`
}

// StatusOf trả mã HTTP của loại lỗi kind; loại lạ là 422.
func StatusOf(kind apperr.Kind) int {
	switch kind {
	case apperr.Validation:
		return http.StatusBadRequest
	case apperr.Unauthorized, apperr.StepUpRequired:
		return http.StatusUnauthorized
	case apperr.Forbidden:
		return http.StatusForbidden
	case apperr.NotFound:
		return http.StatusNotFound
	case apperr.Conflict:
		return http.StatusConflict
	default:
		return http.StatusUnprocessableEntity
	}
}

// ProblemOf ánh xạ err sang ProblemDetails. *apperr.Error (kể cả bọc trong err) giữ mã và loại;
// lỗi khác thành 500 mã InternalErrorCode, không đưa nội dung err ra ngoài.
func ProblemOf(err error) Problem {
	var appError *apperr.Error
	if !errors.As(err, &appError) {
		return Problem{Type: ProblemTypePrefix + InternalErrorCode, Title: InternalErrorCode, Status: http.StatusInternalServerError, Code: InternalErrorCode}
	}
	return Problem{
		Type: ProblemTypePrefix + appError.Code, Title: appError.Code, Status: StatusOf(appError.Kind),
		Detail: appError.Detail, Code: appError.Code, Details: appError.Details,
	}
}

// WriteProblem ghi err dạng application/problem+json theo ProblemOf.
// Lỗi 500 được log đầy đủ (kèm trace qua ctx của request) nhưng client chỉ nhận thông báo chung.
// Lỗi apperr.StepUpRequired kèm header WWW-Authenticate theo RFC 9470.
func WriteProblem(w http.ResponseWriter, r *http.Request, err error) {
	problem := ProblemOf(err)
	if problem.Status == http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "lỗi không mong đợi", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	var appError *apperr.Error
	if errors.As(err, &appError) && appError.Kind == apperr.StepUpRequired {
		w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_user_authentication"`)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(problem.Status)
	_ = json.NewEncoder(w).Encode(problem)
}

// Guard trả middleware chạy check trên ctx của request: check trả lỗi thì ghi ProblemDetails và dừng, nil thì đi tiếp.
// Dùng với các hàm kiểm của authz, vd. httpx.Guard(authz.Permission("catalog.product.write")).
func Guard(check func(ctx context.Context) error) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := check(r.Context()); err != nil {
				WriteProblem(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Recover bọc next: panic trong handler thành 500 ProblemDetails và được log, server không chết.
// http.ErrAbortHandler được ném lại để net/http huỷ kết nối như mặc định.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				slog.ErrorContext(r.Context(), "panic trong handler", "method", r.Method, "path", r.URL.Path, "panic", recovered)
				WriteProblem(w, r, errPanic)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

var errPanic = errors.New("panic")

// ReadinessCheck kiểm một phụ thuộc cho /health/ready (vd. pool.Ping); trả lỗi nếu chưa sẵn sàng.
type ReadinessCheck func(ctx context.Context) error

// Health đăng ký vào mux GET /health/live (process còn chạy, luôn 200) và GET /health/ready
// (200 khi mọi check trong checks qua trong 2 giây, ngược lại 503 kèm tên check lỗi, không lộ chi tiết lỗi).
func Health(mux *http.ServeMux, checks map[string]ReadinessCheck) {
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		failed := map[string]string{}
		for name, check := range checks {
			if err := check(ctx); err != nil {
				slog.WarnContext(ctx, "health check lỗi", "check", name, "error", err)
				failed[name] = "down"
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if len(failed) > 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"failed": failed})
	})
}
