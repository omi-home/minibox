// Package api là tầng HTTP mỏng của service localization: cài interface sinh từ contracts/openapi/localization.yaml (gen),
// mỗi handler map request → input → gọi app → map output; lỗi trả về được httpx ánh xạ sang RFC 9457. Không import store.
package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/google/uuid"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"minibox/pkg/apperr"
	"minibox/pkg/authz"
	"minibox/pkg/httpx"
	"minibox/pkg/idempotency"
	"minibox/pkg/uow"
	"minibox/services/localization/internal/api/gen"
	"minibox/services/localization/internal/app"
	"minibox/services/localization/internal/app/command"
	"minibox/services/localization/internal/app/query"
)

// ErrRequestInvalid là lỗi khi request lệch hợp đồng OpenAPI (thiếu trường, sai kiểu, JSON hỏng).
var ErrRequestInvalid = apperr.New(apperr.Validation, "request.invalid", "Request không đúng hợp đồng API.")

// public đánh dấu route công khai trong routePermissions: không đòi đăng nhập.
const public = ""

// routePermissions khai quyền của từng route (mẫu ServeMux "METHOD /path"); public = công khai. Route không có trong bảng
// bị chặn 403 (fail-closed); TestMoiRouteCoQuyen bắt route mới quên khai.
var routePermissions = map[string]string{
	"GET /messages/{locale}/{namespace}":                public,
	"GET /locales":                                      public,
	"GET /currencies":                                   public,
	"GET /admin/locales":                                app.PermissionLocaleManage,
	"POST /admin/locales":                               app.PermissionLocaleManage,
	"PUT /admin/locales/{code}":                         app.PermissionLocaleManage,
	"GET /admin/messages":                               app.PermissionMessageManage,
	"PUT /admin/messages/{namespace}/{key}/{locale}":    app.PermissionMessageManage,
	"POST /admin/messages/{namespace}/{locale}/publish": app.PermissionMessagePublish,
}

// Server cài gen.StrictServerInterface bằng các handler của app.
type Server struct {
	createLocale     *command.CreateLocale
	updateLocale     *command.UpdateLocale
	saveMessageDraft *command.SaveMessageDraft
	publishMessages  *command.PublishMessages
	locales          *query.Locales
	messages         *query.Messages
}

// NewServer ghép Server từ handler app (gọi ở cmd/localization).
func NewServer(createLocale *command.CreateLocale, updateLocale *command.UpdateLocale, saveMessageDraft *command.SaveMessageDraft,
	publishMessages *command.PublishMessages, locales *query.Locales, messages *query.Messages) *Server {
	return &Server{createLocale: createLocale, updateLocale: updateLocale, saveMessageDraft: saveMessageDraft,
		publishMessages: publishMessages, locales: locales, messages: messages}
}

// Handler trả http.Handler của API. Mỗi route chạy theo thứ tự cố định: httpx.Guard(authz.Permission(quyền của route), bỏ
// qua với route công khai) → idempotency.Middleware (route ghi, cùng unitOfWork với handler) → validate request theo OpenAPI
// → handler. Recover, OpenTelemetry và authn bọc ngoài ở cmd/localization.
func (server *Server) Handler(unitOfWork *uow.UnitOfWork) (http.Handler, error) {
	spec, err := gen.GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("api: đọc spec nhúng: %w", err)
	}
	validate := nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		SilenceServersWarning: true,
		// Xác thực do authn/authz làm; validator chỉ kiểm hình thức request.
		Options: openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, _ nethttpmiddleware.ErrorHandlerOpts) {
			writeRequestInvalid(w, r, err)
		},
	})
	idempotent := idempotency.Middleware(unitOfWork)
	route := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			permission, ok := routePermissions[r.Pattern]
			if !ok {
				httpx.WriteProblem(w, r, authz.ErrForbidden)
				return
			}
			handler := validate(next)
			if r.Method != http.MethodGet {
				handler = idempotent(handler)
			}
			if permission != public {
				handler = httpx.Guard(authz.Permission(permission))(handler)
			}
			handler.ServeHTTP(w, r)
		})
	}
	strict := gen.NewStrictHandlerWithOptions(server, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  writeRequestInvalid,
		ResponseErrorHandlerFunc: httpx.WriteProblem,
	})
	return gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{
		Middlewares:      []gen.MiddlewareFunc{route},
		ErrorHandlerFunc: writeRequestInvalid,
	}), nil
}

// writeRequestInvalid trả 400 ErrRequestInvalid kèm mô tả lỗi kiểm hợp đồng (chỉ nói về request của chính client).
func writeRequestInvalid(w http.ResponseWriter, r *http.Request, err error) {
	problem := *ErrRequestInvalid
	problem.Details = []string{err.Error()}
	httpx.WriteProblem(w, r, &problem)
}

// optional đổi chuỗi rỗng thành nil (null trong JSON).
func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// valueOf đổi nil thành chuỗi rỗng (quy ước "không có" của app).
func valueOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// matchesETag báo If-None-Match (danh sách ETag phân tách dấu phẩy, hoặc *) có khớp etag theo so sánh yếu (RFC 9110 §13.1.2).
func matchesETag(ifNoneMatch *string, etag string) bool {
	if ifNoneMatch == nil {
		return false
	}
	for _, candidate := range strings.Split(*ifNoneMatch, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == "*" || candidate == etag {
			return true
		}
	}
	return false
}

// GetPublishedMessages cài GET /messages/{locale}/{namespace}: Cache-Control no-cache (BFF giữ bản sao nhưng hỏi lại bằng
// If-None-Match), ETag trùng → 304 không thân.
func (server *Server) GetPublishedMessages(ctx context.Context, request gen.GetPublishedMessagesRequestObject) (gen.GetPublishedMessagesResponseObject, error) {
	messages, etag, err := server.messages.GetPublished(ctx, request.Locale, request.Namespace)
	if err != nil {
		return nil, err
	}
	if matchesETag(request.Params.IfNoneMatch, etag) {
		return gen.GetPublishedMessages304Response{}, nil
	}
	cacheControl := "no-cache"
	return gen.GetPublishedMessages200JSONResponse{
		Body:    gen.PublishedMessagesDto{Locale: messages.Locale, Namespace: messages.Namespace, Messages: messages.Messages},
		Headers: gen.GetPublishedMessages200ResponseHeaders{ETag: &etag, CacheControl: &cacheControl},
	}, nil
}

// ListLocales cài GET /locales.
func (server *Server) ListLocales(ctx context.Context, _ gen.ListLocalesRequestObject) (gen.ListLocalesResponseObject, error) {
	locales, err := server.locales.ListEnabled(ctx)
	if err != nil {
		return nil, err
	}
	response := make(gen.ListLocales200JSONResponse, 0, len(locales))
	for _, locale := range locales {
		response = append(response, gen.LocaleDto{Code: locale.Code, Name: locale.Name, FallbackCode: optional(locale.FallbackCode)})
	}
	return response, nil
}

// ListAllLocales cài GET /admin/locales.
func (server *Server) ListAllLocales(ctx context.Context, _ gen.ListAllLocalesRequestObject) (gen.ListAllLocalesResponseObject, error) {
	locales, err := server.locales.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	response := make(gen.ListAllLocales200JSONResponse, 0, len(locales))
	for _, locale := range locales {
		response = append(response, gen.LocaleAdminDto{Code: locale.Code, Name: locale.Name, Enabled: locale.Enabled,
			SortOrder: locale.SortOrder, FallbackCode: optional(locale.FallbackCode), Version: locale.Version})
	}
	return response, nil
}

// CreateLocale cài POST /admin/locales.
func (server *Server) CreateLocale(ctx context.Context, request gen.CreateLocaleRequestObject) (gen.CreateLocaleResponseObject, error) {
	err := server.createLocale.Handle(ctx, command.CreateLocaleInput{Code: request.Body.Code, Name: request.Body.Name,
		SortOrder: request.Body.SortOrder, FallbackCode: valueOf(request.Body.FallbackCode)})
	if err != nil {
		return nil, err
	}
	return gen.CreateLocale204Response{}, nil
}

// UpdateLocale cài PUT /admin/locales/{code}.
func (server *Server) UpdateLocale(ctx context.Context, request gen.UpdateLocaleRequestObject) (gen.UpdateLocaleResponseObject, error) {
	err := server.updateLocale.Handle(ctx, command.UpdateLocaleInput{Code: request.Code, Name: request.Body.Name, Enabled: request.Body.Enabled,
		SortOrder: request.Body.SortOrder, FallbackCode: valueOf(request.Body.FallbackCode), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.UpdateLocale204Response{}, nil
}

// ListCurrencies cài GET /currencies.
func (server *Server) ListCurrencies(ctx context.Context, _ gen.ListCurrenciesRequestObject) (gen.ListCurrenciesResponseObject, error) {
	currencies, err := server.locales.ListCurrencies(ctx)
	if err != nil {
		return nil, err
	}
	response := make(gen.ListCurrencies200JSONResponse, 0, len(currencies))
	for _, currency := range currencies {
		response = append(response, gen.CurrencyDto{Code: currency.Code, Name: currency.Name, Symbol: currency.Symbol,
			MinorUnit: currency.MinorUnit, VndPerUnit: currency.VndPerUnit, RateEffectiveAt: currency.RateEffectiveAt})
	}
	return response, nil
}

// ListMessages cài GET /admin/messages.
func (server *Server) ListMessages(ctx context.Context, request gen.ListMessagesRequestObject) (gen.ListMessagesResponseObject, error) {
	messages, err := server.messages.List(ctx, request.Params.Namespace, valueOf(request.Params.Locale))
	if err != nil {
		return nil, err
	}
	response := make(gen.ListMessages200JSONResponse, 0, len(messages))
	for _, message := range messages {
		id, err := uuid.Parse(message.ID)
		if err != nil {
			return nil, fmt.Errorf("api: id chuỗi: %w", err)
		}
		response = append(response, gen.UiMessageDto{Id: id, Namespace: message.Namespace, Key: message.Key, Locale: message.Locale,
			DraftText: message.DraftText, PublishedText: message.PublishedText, PublishedAt: message.PublishedAt,
			UpdatedAt: message.UpdatedAt, Version: message.Version})
	}
	return response, nil
}

// SaveMessageDraft cài PUT /admin/messages/{namespace}/{key}/{locale}.
func (server *Server) SaveMessageDraft(ctx context.Context, request gen.SaveMessageDraftRequestObject) (gen.SaveMessageDraftResponseObject, error) {
	err := server.saveMessageDraft.Handle(ctx, command.SaveMessageDraftInput{Namespace: request.Namespace, Key: request.Key,
		Locale: request.Locale, Text: request.Body.Text, Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.SaveMessageDraft204Response{}, nil
}

// PublishMessages cài POST /admin/messages/{namespace}/{locale}/publish.
func (server *Server) PublishMessages(ctx context.Context, request gen.PublishMessagesRequestObject) (gen.PublishMessagesResponseObject, error) {
	published, err := server.publishMessages.Handle(ctx, command.PublishMessagesInput{Namespace: request.Namespace, Locale: request.Locale})
	if err != nil {
		return nil, err
	}
	return gen.PublishMessages200JSONResponse{Published: int32(published)}, nil
}
