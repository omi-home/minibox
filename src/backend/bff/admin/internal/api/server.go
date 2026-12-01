// Package api là bff-admin (spec §1.1): API theo màn hình của app admin, cài interface sinh từ contracts/openapi/bff-admin.yaml
// (gen). BFF giữ phiên trong cookie mã hoá, làm mới token, kiểm Origin chống CSRF, gọi identity/localization bằng client Go
// sinh từ hợp đồng của service (kèm token người dùng, Idempotency-Key cho route ghi) và dịch lỗi theo locale. Không có nghiệp vụ.
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/google/uuid"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"minibox/bff/admin/internal/api/gen"
	"minibox/bff/admin/internal/clients/identity"
	"minibox/bff/admin/internal/clients/localization"
	"minibox/bff/admin/internal/integrations/messages"
)

// managedNamespaces là các namespace chuỗi admin quản lý được, cùng enum Namespace trong bff-admin.yaml.
var managedNamespaces = []gen.Namespace{gen.Admin, gen.Shop}

// Config là phụ thuộc của Server do cmd/bff-admin ghép.
type Config struct {
	// Identity và Localization là client của service (mạng nội bộ).
	Identity     *identity.ClientWithResponses
	Localization *localization.ClientWithResponses
	// Messages là cache chuỗi giao diện dùng để dịch lỗi và trả /api/ui.
	Messages *messages.Cache
	// Sealer mã hoá cookie phiên.
	Sealer *SessionSealer
	// Origin là origin công khai của app admin (vd. https://admin.minibox.vn), so với header Origin của request ghi.
	Origin string
	// Now là đồng hồ (test thay được).
	Now func() time.Time
}

// Server cài gen.StrictServerInterface.
type Server struct {
	identity     *identity.ClientWithResponses
	localization *localization.ClientWithResponses
	messages     *messages.Cache
	sealer       *SessionSealer
	refresher    *sessionRefresher
	origin       string
	now          func() time.Time
}

// NewServer tạo Server từ config.
func NewServer(config Config) *Server {
	server := &Server{identity: config.Identity, localization: config.Localization, messages: config.Messages,
		sealer: config.Sealer, origin: config.Origin, now: config.Now}
	server.refresher = &sessionRefresher{exchange: server.exchangeRefreshToken}
	return server
}

// Handler trả http.Handler của BFF, thứ tự cố định: phiên (đọc cookie, làm mới token) → kiểm Origin (route ghi) → ghi thông tin
// request vào ctx → validate request theo OpenAPI → handler. Recover, OpenTelemetry và health bọc ngoài ở cmd/bff-admin.
func (server *Server) Handler() (http.Handler, error) {
	spec, err := gen.GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("api: đọc spec nhúng: %w", err)
	}
	validate := nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		SilenceServersWarning: true,
		Options:               openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		ErrorHandlerWithOpts: func(_ context.Context, _ error, w http.ResponseWriter, r *http.Request, _ nethttpmiddleware.ErrorHandlerOpts) {
			server.writeProblem(w, r, ErrRequestInvalid)
		},
	})
	writeRequestInvalid := func(w http.ResponseWriter, r *http.Request, _ error) { server.writeProblem(w, r, ErrRequestInvalid) }
	strict := gen.NewStrictHandlerWithOptions(server, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  writeRequestInvalid,
		ResponseErrorHandlerFunc: server.writeProblem,
	})
	routes := gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{
		Middlewares:      []gen.MiddlewareFunc{validate},
		ErrorHandlerFunc: writeRequestInvalid,
	})
	rejectOrigin := func(w http.ResponseWriter, r *http.Request) { server.writeProblem(w, r, ErrBadOrigin) }
	return sessions(server.sealer, server.refresher, server.now)(sameOrigin(server.origin, rejectOrigin)(withRequestInfo(routes))), nil
}

// requestInfo là phần của request mà handler strict (chỉ có ctx) cần.
type requestInfo struct {
	clientIP       string
	localeCookie   string
	acceptLanguage string
}

type requestInfoKey struct{}

func withRequestInfo(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := requestInfo{clientIP: clientIP(r), acceptLanguage: r.Header.Get("Accept-Language")}
		if cookie, err := r.Cookie(LocaleCookie); err == nil {
			info.localeCookie = cookie.Value
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestInfoKey{}, info)))
	})
}

func requestInfoFrom(ctx context.Context) requestInfo {
	info, _ := ctx.Value(requestInfoKey{}).(requestInfo)
	return info
}

// clientIP lấy IP của trình duyệt cho giới hạn đăng nhập ở identity: Caddy ghi đè X-Forwarded-For, lấy phần tử cuối để client
// không chèn IP giả lên đầu (173.173); không có header thì dùng địa chỉ kết nối.
func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, found := strings.Cut(r.RemoteAddr, ":")
	if !found || strings.Count(r.RemoteAddr, ":") > 1 {
		return r.RemoteAddr
	}
	return host
}

// requestEditor là RequestEditorFn của client sinh (identity và localization cùng kiểu nền).
type requestEditor = func(ctx context.Context, request *http.Request) error

// bearer gắn access token của phiên vào request tới service.
func bearer(session *Session) requestEditor {
	return func(_ context.Context, request *http.Request) error {
		request.Header.Set("Authorization", "Bearer "+session.AccessToken)
		return nil
	}
}

// idempotencyKey chuyển tiếp Idempotency-Key của trình duyệt, thiếu thì sinh mới (spec §2: mọi API ghi từ BFF có khoá).
func idempotencyKey(key *gen.IdempotencyKey) requestEditor {
	return func(_ context.Context, request *http.Request) error {
		if key != nil && *key != "" {
			request.Header.Set("Idempotency-Key", *key)
		} else {
			request.Header.Set("Idempotency-Key", uuid.NewString())
		}
		return nil
	}
}

// callFailed bọc lỗi mạng khi gọi service.
func callFailed(service string, err error) error {
	return fmt.Errorf("%w: gọi %s: %w", ErrServiceUnavailable, service, err)
}

func identityFailure(status int, problem *identity.Problem) error {
	if problem == nil {
		return upstreamError(status, "", "")
	}
	return upstreamError(status, problem.Code, valueOf(problem.Detail))
}

func localizationFailure(status int, problem *localization.Problem) error {
	if problem == nil {
		return upstreamError(status, "", "")
	}
	return upstreamError(status, valueOf(problem.Code), valueOf(problem.Detail))
}

func valueOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func sessionOf(token *identity.TokenResponse) *Session {
	return &Session{AccessToken: token.AccessToken, AccessTokenExpiresAt: token.AccessTokenExpiresAt, RefreshToken: token.RefreshToken,
		RefreshTokenExpiresAt: token.RefreshTokenExpiresAt, AuthMethods: token.AuthMethods}
}

// exchangeRefreshToken gọi identity /auth/refresh: 200 → phiên mới; 4xx → bị từ chối (bỏ phiên); lỗi mạng/5xx → tạm lỗi.
func (server *Server) exchangeRefreshToken(ctx context.Context, refreshToken string) refreshOutcome {
	response, err := server.identity.RefreshSessionWithResponse(ctx, identity.RefreshRequest{RefreshToken: refreshToken})
	switch {
	case err != nil || response.StatusCode() >= http.StatusInternalServerError:
		return refreshOutcome{unavailable: true}
	case response.JSON200 != nil:
		return refreshOutcome{session: sessionOf(response.JSON200)}
	default:
		return refreshOutcome{}
	}
}

func requireSession(ctx context.Context) (*Session, error) {
	session := currentSession(ctx)
	if session == nil {
		return nil, ErrUnauthenticated
	}
	return session, nil
}

// permissionsOf đọc claim perms (object hoặc chuỗi JSON) trong payload của access token. Không kiểm chữ ký: token do BFF nhận
// thẳng từ identity, quyền chỉ dùng lọc menu (service tự kiểm). Token hỏng → rỗng.
func permissionsOf(accessToken string) map[string][]string {
	permissions := map[string][]string{}
	parts := strings.Split(accessToken, ".")
	if len(parts) != 3 {
		return permissions
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return permissions
	}
	var claims struct {
		Perms json.RawMessage `json:"perms"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return permissions
	}
	raw := []byte(claims.Perms)
	var encoded string
	if json.Unmarshal(raw, &encoded) == nil {
		raw = []byte(encoded)
	}
	var scopes map[string]json.RawMessage
	if json.Unmarshal(raw, &scopes) != nil {
		return permissions
	}
	for scope, value := range scopes {
		var codes []*string
		if json.Unmarshal(value, &codes) != nil {
			continue // phạm vi sai dạng bị bỏ, phạm vi khác vẫn dùng
		}
		permissions[scope] = []string{}
		for _, code := range codes {
			if code != nil { // {"wh:2":[null]} không làm hỏng menu (173.73)
				permissions[scope] = append(permissions[scope], *code)
			}
		}
	}
	return permissions
}

// GetSession cài GET /api/session.
func (server *Server) GetSession(ctx context.Context, _ gen.GetSessionRequestObject) (gen.GetSessionResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetSession200JSONResponse{AuthMethods: session.AuthMethods, Permissions: permissionsOf(session.AccessToken)}, nil
}

// Login cài POST /api/auth/login: identity mở phiên pwd, BFF đặt cookie phiên.
func (server *Server) Login(ctx context.Context, request gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	response, err := server.identity.LoginWithResponse(ctx, identity.LoginRequest{
		Identifier: request.Body.Identifier, Password: request.Body.Password, Ip: requestInfoFrom(ctx).clientIP})
	if err != nil {
		return nil, callFailed("identity", err)
	}
	if response.JSON200 == nil {
		return nil, identityFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	replaceSession(ctx, sessionOf(response.JSON200))
	return gen.Login204Response{}, nil
}

// Logout cài POST /api/auth/logout: thu hồi phiên ở identity (lỗi bỏ qua vì người dùng đã yêu cầu thoát, refresh token tự hết
// hạn) và xoá cookie.
func (server *Server) Logout(ctx context.Context, _ gen.LogoutRequestObject) (gen.LogoutResponseObject, error) {
	if session := currentSession(ctx); session != nil {
		_, _ = server.identity.LogoutWithResponse(ctx, identity.RefreshRequest{RefreshToken: session.RefreshToken})
	}
	clearSession(ctx)
	return gen.Logout204Response{}, nil
}

// VerifyMfa cài POST /api/auth/mfa: phiên mới (có mfa) thay phiên cũ; identity thu hồi refresh token cũ.
func (server *Server) VerifyMfa(ctx context.Context, request gen.VerifyMfaRequestObject) (gen.VerifyMfaResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	response, err := server.identity.VerifyMfaWithResponse(ctx,
		identity.MfaVerifyRequest{Code: request.Body.Code, RefreshToken: &session.RefreshToken}, bearer(session))
	if err != nil {
		return nil, callFailed("identity", err)
	}
	if response.JSON200 == nil {
		return nil, identityFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	replaceSession(ctx, sessionOf(response.JSON200))
	return gen.VerifyMfa204Response{}, nil
}

// BeginMfaEnrollment cài POST /api/auth/mfa/enroll.
func (server *Server) BeginMfaEnrollment(ctx context.Context, _ gen.BeginMfaEnrollmentRequestObject) (gen.BeginMfaEnrollmentResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	response, err := server.identity.BeginMfaEnrollmentWithResponse(ctx, bearer(session))
	if err != nil {
		return nil, callFailed("identity", err)
	}
	if response.JSON200 == nil {
		return nil, identityFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	return gen.BeginMfaEnrollment200JSONResponse{Secret: response.JSON200.Secret, OtpauthUri: response.JSON200.OtpauthUri}, nil
}

// ConfirmMfaEnrollment cài POST /api/auth/mfa/enroll/confirm.
func (server *Server) ConfirmMfaEnrollment(ctx context.Context, request gen.ConfirmMfaEnrollmentRequestObject) (gen.ConfirmMfaEnrollmentResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	response, err := server.identity.ConfirmMfaEnrollmentWithResponse(ctx, identity.MfaConfirmRequest{Code: request.Body.Code}, bearer(session))
	if err != nil {
		return nil, callFailed("identity", err)
	}
	if response.JSON200 == nil {
		return nil, identityFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	return gen.ConfirmMfaEnrollment200JSONResponse{RecoveryCodes: *response.JSON200}, nil
}

// GetUi cài GET /api/ui.
func (server *Server) GetUi(ctx context.Context, _ gen.GetUiRequestObject) (gen.GetUiResponseObject, error) {
	info := requestInfoFrom(ctx)
	enabled := server.messages.Locales(ctx)
	locale := resolveLocale(info.localeCookie, info.acceptLanguage, enabled)
	locales := make([]gen.LocaleOption, 0, len(enabled))
	for _, option := range enabled {
		locales = append(locales, gen.LocaleOption{Code: option.Code, Name: option.Name})
	}
	return gen.GetUi200JSONResponse{Locale: locale, Locales: locales, Messages: server.messages.Messages(ctx, locale, messagesNamespace)}, nil
}

// listMessages gọi localization /admin/messages của namespace.
func (server *Server) listMessages(ctx context.Context, session *Session, namespace gen.Namespace) ([]gen.UiMessage, error) {
	response, err := server.localization.ListMessagesWithResponse(ctx, &localization.ListMessagesParams{Namespace: string(namespace)}, bearer(session))
	if err != nil {
		return nil, callFailed("localization", err)
	}
	if response.JSON200 == nil {
		return nil, localizationFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	result := make([]gen.UiMessage, 0, len(*response.JSON200))
	for _, message := range *response.JSON200 {
		result = append(result, gen.UiMessage(message))
	}
	return result, nil
}

// listAllLocales gọi localization /admin/locales (cần localization.locale.manage).
func (server *Server) listAllLocales(ctx context.Context, session *Session) ([]gen.Language, error) {
	response, err := server.localization.ListAllLocalesWithResponse(ctx, bearer(session))
	if err != nil {
		return nil, callFailed("localization", err)
	}
	if response.JSON200 == nil {
		return nil, localizationFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	result := make([]gen.Language, 0, len(*response.JSON200))
	for _, locale := range *response.JSON200 {
		result = append(result, gen.Language(locale))
	}
	return result, nil
}

// GetTranslations cài GET /api/settings/translations. Người chỉ có quyền bản dịch không xem được /admin/locales: cột lấy theo
// các locale đang bật.
func (server *Server) GetTranslations(ctx context.Context, request gen.GetTranslationsRequestObject) (gen.GetTranslationsResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	var all []gen.Language
	var allErr error
	var wait sync.WaitGroup
	wait.Go(func() { all, allErr = server.listAllLocales(ctx, session) })
	messagesList, err := server.listMessages(ctx, session, request.Params.Namespace)
	wait.Wait()
	if err != nil {
		return nil, err
	}
	var locales []gen.TranslationLocale
	if allErr == nil {
		for _, locale := range all {
			locales = append(locales, gen.TranslationLocale{Code: locale.Code, Name: locale.Name, Enabled: locale.Enabled})
		}
	} else {
		for _, locale := range server.messages.Locales(ctx) {
			locales = append(locales, gen.TranslationLocale{Code: locale.Code, Name: locale.Name, Enabled: true})
		}
	}
	return gen.GetTranslations200JSONResponse{Locales: locales, Messages: messagesList}, nil
}

// SaveTranslationDraft cài PUT /api/settings/translations/{namespace}/{key}/{locale}.
func (server *Server) SaveTranslationDraft(ctx context.Context, request gen.SaveTranslationDraftRequestObject) (gen.SaveTranslationDraftResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	response, err := server.localization.SaveMessageDraftWithResponse(ctx, string(request.Namespace), request.Key, request.Locale,
		localization.SaveMessageDraftRequest{Text: request.Body.Text, Version: request.Body.Version},
		bearer(session), idempotencyKey(request.Params.IdempotencyKey))
	if err != nil {
		return nil, callFailed("localization", err)
	}
	if response.StatusCode() != http.StatusNoContent {
		return nil, localizationFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	return gen.SaveTranslationDraft204Response{}, nil
}

// PublishTranslations cài POST /api/settings/translations/{namespace}/{locale}/publish; bỏ cache chuỗi của namespace để chính
// BFF thấy ngay bản vừa xuất bản.
func (server *Server) PublishTranslations(ctx context.Context, request gen.PublishTranslationsRequestObject) (gen.PublishTranslationsResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	response, err := server.localization.PublishMessagesWithResponse(ctx, string(request.Namespace), request.Locale,
		bearer(session), idempotencyKey(request.Params.IdempotencyKey))
	if err != nil {
		return nil, callFailed("localization", err)
	}
	if response.JSON200 == nil {
		return nil, localizationFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	server.messages.Forget(string(request.Namespace))
	return gen.PublishTranslations200JSONResponse{Published: response.JSON200.Published}, nil
}

// GetLanguages cài GET /api/settings/languages: lỗi của /admin/locales (vd. 403) trả nguyên; thiếu quyền xem bản dịch thì
// messages là null thay vì đếm sai.
func (server *Server) GetLanguages(ctx context.Context, _ gen.GetLanguagesRequestObject) (gen.GetLanguagesResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	byNamespace := make([][]gen.UiMessage, len(managedNamespaces))
	failures := make([]error, len(managedNamespaces))
	var wait sync.WaitGroup
	for i, namespace := range managedNamespaces {
		wait.Go(func() { byNamespace[i], failures[i] = server.listMessages(ctx, session, namespace) })
	}
	locales, err := server.listAllLocales(ctx, session)
	wait.Wait()
	if err != nil {
		return nil, err
	}
	response := gen.GetLanguages200JSONResponse{Locales: locales}
	if errors.Join(failures...) == nil {
		all := []gen.UiMessage{}
		for _, list := range byNamespace {
			all = append(all, list...)
		}
		response.Messages = &all
	}
	return response, nil
}

// CreateLanguage cài POST /api/settings/languages.
func (server *Server) CreateLanguage(ctx context.Context, request gen.CreateLanguageRequestObject) (gen.CreateLanguageResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	response, err := server.localization.CreateLocaleWithResponse(ctx, localization.CreateLocaleRequest(*request.Body),
		bearer(session), idempotencyKey(request.Params.IdempotencyKey))
	if err != nil {
		return nil, callFailed("localization", err)
	}
	if response.StatusCode() != http.StatusNoContent {
		return nil, localizationFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	server.messages.ForgetAll()
	return gen.CreateLanguage204Response{}, nil
}

// UpdateLanguage cài PUT /api/settings/languages/{code}.
func (server *Server) UpdateLanguage(ctx context.Context, request gen.UpdateLanguageRequestObject) (gen.UpdateLanguageResponseObject, error) {
	session, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	response, err := server.localization.UpdateLocaleWithResponse(ctx, request.Code, localization.UpdateLocaleRequest(*request.Body),
		bearer(session), idempotencyKey(request.Params.IdempotencyKey))
	if err != nil {
		return nil, callFailed("localization", err)
	}
	if response.StatusCode() != http.StatusNoContent {
		return nil, localizationFailure(response.StatusCode(), response.ApplicationproblemJSONDefault)
	}
	server.messages.ForgetAll()
	return gen.UpdateLanguage204Response{}, nil
}
