package otelx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func Test_ac224_2_redact_text(t *testing.T) {
	for input, want := range map[string]string{
		"Authorization: Bearer abc.def":              "Authorization: Bearer ***",
		"token eyJhbGciOi.eyJzdWIi.sig hết":          "token *** hết",
		"login password=hunter2 ok":                  "login password=*** ok",
		"otp: 123456":                                "otp: ***",
		"gửi tới an.nguyen@example.com":              "gửi tới a***@example.com",
		"gọi 0912345678 hoặc +84912345678":           "gọi ***678 hoặc ***678",
		"đơn 2026113000001 không phải số điện thoại": "đơn 2026113000001 không phải số điện thoại",
	} {
		if redacted := RedactText(input); redacted != want {
			t.Errorf("%q → %q, muốn %q", input, redacted, want)
		}
	}
}

func Test_ac224_2_logger_json_che_va_trace_id(t *testing.T) {
	var buffer bytes.Buffer
	logger := NewLogger(&buffer)
	tracerProvider := sdktrace.NewTracerProvider()
	ctx, span := tracerProvider.Tracer("t").Start(context.Background(), "op")
	logger.InfoContext(ctx, "đăng nhập an@example.com", "password", "hunter2", "otp_code", "1", "options", "giữ", "refresh_token", "x",
		"error", errors.New("Bearer abc"), "n", 3)
	span.End()

	var logged map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &logged); err != nil {
		t.Fatal(err, buffer.String())
	}
	want := map[string]any{"level": "INFO", "message": "đăng nhập a***@example.com", "password": "***", "otp_code": "***",
		"options": "giữ", "refresh_token": "***", "error": "Bearer ***", "n": float64(3), "trace_id": span.SpanContext().TraceID().String()}
	for k, v := range want {
		if logged[k] != v {
			t.Errorf("%s = %v, muốn %v", k, logged[k], v)
		}
	}
	if logged["ts"] == nil || strings.Contains(buffer.String(), "hunter2") {
		t.Fatal(buffer.String())
	}
}

func TestHTTPBoQuaHealth(t *testing.T) {
	spanRecorder := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRecorder)))
	handler := HTTP(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), "svc")
	for _, path := range []string{"/health/ready", "/items"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
	}
	if count := len(spanRecorder.Ended()); count != 1 {
		t.Fatalf("muốn 1 span (bỏ /health), có %d", count)
	}
}

func TestSetupKhongCoEndpoint(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	shutdown, err := Setup(context.Background(), "demo", "Dev")
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
