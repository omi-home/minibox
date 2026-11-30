// Package otelx cấu hình OpenTelemetry cho service Go (spec §8.5): trace OTLP, propagator W3C, log JSON có trace_id
// và che dữ liệu nhạy cảm (mật khẩu, token, OTP; che một phần email/số điện thoại).
package otelx

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// Setup đặt slog mặc định = NewLogger(os.Stdout), propagator TraceContext + Baggage và TracerProvider có resource
// service.name = service, deployment.environment = environment. Exporter OTLP/HTTP chỉ bật khi có OTEL_EXPORTER_OTLP_ENDPOINT
// (Collector cổng 4318); không có thì trace vẫn sinh (log có trace_id) nhưng không gửi đi.
// Gọi shutdown khi tắt service để đẩy nốt span.
func Setup(ctx context.Context, service, environment string) (shutdown func(context.Context) error, err error) {
	slog.SetDefault(NewLogger(os.Stdout))
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	options := []sdktrace.TracerProviderOption{sdktrace.WithResource(resource.NewSchemaless(
		semconv.ServiceName(service), attribute.String("deployment.environment", strings.ToLower(environment))))}
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" {
		exporter, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, err
		}
		options = append(options, sdktrace.WithBatcher(exporter))
	}
	tracerProvider := sdktrace.NewTracerProvider(options...)
	otel.SetTracerProvider(tracerProvider)
	return tracerProvider.Shutdown, nil
}

// HTTP bọc handler bằng otelhttp (span cho mỗi request, nhận traceparent từ BFF); bỏ qua /health/* để không làm nhiễu trace.
func HTTP(handler http.Handler, operation string) http.Handler {
	return otelhttp.NewHandler(handler, operation, otelhttp.WithFilter(func(r *http.Request) bool {
		return !strings.HasPrefix(r.URL.Path, "/health/")
	}))
}

// NewLogger tạo logger JSON một dòng mỗi bản ghi với trường ts, level, message, trace_id, span_id (khi ctx có span)
// và các attr. Attr có tên nhạy cảm (password, token, otp, secret, authorization, cookie, …) thành "***";
// chuỗi và lỗi được RedactText. Gọi slog.*Context(ctx, …) để có trace_id.
func NewLogger(output io.Writer) *slog.Logger {
	return slog.New(traceHandler{slog.NewJSONHandler(output, &slog.HandlerOptions{ReplaceAttr: redactAttribute})})
}

// redactAttribute đổi tên trường chuẩn (ts, message) và che giá trị nhạy cảm của attribute log.
func redactAttribute(groups []string, logAttribute slog.Attr) slog.Attr {
	if len(groups) == 0 {
		switch logAttribute.Key {
		case slog.TimeKey:
			logAttribute.Key = "ts"
			return logAttribute
		case slog.MessageKey:
			return slog.String("message", RedactText(logAttribute.Value.String()))
		case slog.LevelKey, "trace_id", "span_id":
			return logAttribute
		}
	}
	if sensitiveKeyPattern.MatchString(logAttribute.Key) {
		return slog.String(logAttribute.Key, mask)
	}
	switch value := logAttribute.Value.Any().(type) {
	case string:
		return slog.String(logAttribute.Key, RedactText(value))
	case error:
		return slog.String(logAttribute.Key, RedactText(value.Error()))
	}
	return logAttribute
}

// traceHandler thêm trace_id, span_id của span trong ctx vào mỗi bản ghi log.
type traceHandler struct{ slog.Handler }

func (handler traceHandler) Handle(ctx context.Context, record slog.Record) error {
	if spanContext := trace.SpanContextFromContext(ctx); spanContext.IsValid() {
		record.AddAttrs(slog.String("trace_id", spanContext.TraceID().String()), slog.String("span_id", spanContext.SpanID().String()))
	}
	return handler.Handler.Handle(ctx, record)
}

func (handler traceHandler) WithAttrs(attributes []slog.Attr) slog.Handler {
	return traceHandler{handler.Handler.WithAttrs(attributes)}
}

func (handler traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{handler.Handler.WithGroup(name)}
}

// mask thay cho phần bị che.
const mask = "***"

var (
	// Ranh giới từ để "otp" không khớp "options"/"footprint".
	sensitiveKeyPattern = regexp.MustCompile(`(?i)password|passwd|pwd|secret|token|(^|[_\-.])otp($|[_\-.])|authorization|cookie|recovery_?code|api_?key`)
	jwtPattern          = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`)
	bearerPattern       = regexp.MustCompile(`(?i)bearer\s+\S+`)
	keyValuePattern     = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|token|otp)(\s*[=:]\s*)\S+`)
	emailPattern        = regexp.MustCompile(`([A-Za-z0-9._%+-]+)@([A-Za-z0-9.-]+\.[A-Za-z]{2,})`)
	// ponytail: chỉ số Việt Nam 0xxxxxxxxx / +84xxxxxxxxx; số nước ngoài chưa che, thêm khi có khách quốc tế.
	phonePattern = regexp.MustCompile(`(?:\+84|\b0)\d{9,10}\b`)
)

// RedactText che trong text: JWT, "Bearer …", cặp password=…/token: …, email (giữ ký tự đầu và tên miền),
// số điện thoại Việt Nam (giữ 3 số cuối).
func RedactText(text string) string {
	text = jwtPattern.ReplaceAllString(text, mask)
	text = bearerPattern.ReplaceAllString(text, "Bearer "+mask)
	text = keyValuePattern.ReplaceAllString(text, "$1$2"+mask)
	text = emailPattern.ReplaceAllStringFunc(text, func(match string) string {
		atIndex := strings.IndexByte(match, '@')
		return match[:1] + mask + match[atIndex:]
	})
	return phonePattern.ReplaceAllStringFunc(text, func(match string) string { return mask + match[len(match)-3:] })
}
