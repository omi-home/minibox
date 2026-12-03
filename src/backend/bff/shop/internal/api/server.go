// Package api là bff-shop (spec §1.1, §3.2, §3.3): API theo màn hình của app shop, cài interface sinh từ
// contracts/openapi/bff-shop.yaml (gen). BFF giữ phiên khách trong cookie mã hoá, làm mới token, chạy OAuth PKCE với
// Google/Facebook, kiểm Origin chống CSRF, gọi identity/localization bằng client Go sinh từ hợp đồng của service, trả chuỗi giao
// diện theo locale và dịch lỗi. Không có nghiệp vụ.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"minibox/bff/shop/internal/api/gen"
	"minibox/bff/shop/internal/clients/catalog"
	"minibox/bff/shop/internal/clients/content"
	"minibox/bff/shop/internal/clients/identity"
	"minibox/bff/shop/internal/clients/localization"
	"minibox/bff/shop/internal/integrations/messages"
	"minibox/pkg/apperr"
)

// maxRequestBody giới hạn thân request: form xác thực chỉ vài trường, chặn thân lớn trước khi validator đọc hết (235.95).
const maxRequestBody = 8 << 10

// Config là phụ thuộc của Server do cmd/bff-shop ghép.
type Config struct {
	// Identity là client của service identity (mạng nội bộ).
	Identity *identity.ClientWithResponses
	// Catalog là client route công khai của service catalog (mạng nội bộ).
	Catalog *catalog.ClientWithResponses
	// Content là client route công khai của service content (ảnh sản phẩm).
	Content *content.ClientWithResponses
	// Localization là client của service localization (tiền tệ và tỷ giá; chuỗi đi qua Messages).
	Localization *localization.ClientWithResponses
	// Messages là cache chuỗi giao diện và locale đang bật.
	Messages *messages.Cache
	// Sealer mã hoá cookie phiên, luồng OAuth, liên kết.
	Sealer *Sealer
	// Origin là origin công khai của app shop (vd. https://minibox.vn): so với header Origin của request ghi, dựng redirect URI
	// của OAuth và URL chuyển về.
	Origin string
	// OAuth là cấu hình đăng nhập Google/Facebook.
	OAuth OAuthConfig
	// Now là đồng hồ (test thay được).
	Now func() time.Time
}

// Server cài gen.StrictServerInterface.
type Server struct {
	identity     *identity.ClientWithResponses
	catalog      *catalog.ClientWithResponses
	content      *content.ClientWithResponses
	localization *localization.ClientWithResponses
	messages     *messages.Cache
	sealer       *Sealer
	refresher    *sessionRefresher
	origin       string
	oauth        OAuthConfig
	now          func() time.Time
}

// NewServer tạo Server từ config.
func NewServer(config Config) *Server {
	server := &Server{identity: config.Identity, catalog: config.Catalog, content: config.Content, localization: config.Localization, messages: config.Messages, sealer: config.Sealer, origin: config.Origin,
		oauth: config.OAuth, now: config.Now}
	server.refresher = &sessionRefresher{exchange: server.exchangeRefreshToken}
	return server
}

// Handler trả http.Handler của BFF, thứ tự cố định: giới hạn thân → cookie (phiên đã làm mới, luồng OAuth, liên kết) → kiểm
// Origin (route ghi) → ghi thông tin request vào ctx → validate request theo OpenAPI → handler. Recover, OpenTelemetry và health
// bọc ngoài ở cmd/bff-shop.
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
	withCookies := cookies(server.sealer, server.refresher, server.now)(sameOrigin(server.origin, rejectOrigin)(withRequestInfo(routes)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
		withCookies.ServeHTTP(w, r)
	}), nil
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

// clientIP lấy IP của trình duyệt cho giới hạn tần suất ở identity: Caddy ghi đè X-Forwarded-For, lấy phần tử cuối để client
// không chèn IP giả lên đầu (173.173; đổi trusted_proxies/Cloudflare Tunnel thì xem lại, 173.156); không có header thì dùng
// địa chỉ kết nối (IPv6 qua net.SplitHostPort).
func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// bearer gắn access token của phiên vào request tới identity.
func bearer(session *Session) identity.RequestEditorFn {
	return func(_ context.Context, request *http.Request) error {
		request.Header.Set("Authorization", "Bearer "+session.AccessToken)
		return nil
	}
}

// callFailed bọc lỗi mạng khi gọi identity.
func callFailed(err error) error {
	return fmt.Errorf("%w: gọi identity: %w", ErrServiceUnavailable, err)
}

// expect trả nil khi identity trả đúng mã expected; mã khác thành lỗi của identity, đọc ProblemDetails từ body.
func expect(status int, body []byte, expected int) error {
	if status == expected {
		return nil
	}
	var problem identity.Problem
	if json.Unmarshal(body, &problem) != nil {
		return upstreamError(status, "", "")
	}
	detail := ""
	if problem.Detail != nil {
		detail = *problem.Detail
	}
	return upstreamError(status, problem.Code, detail)
}

// optional đổi chuỗi rỗng/toàn khoảng trắng thành nil (identity hiểu là không nhập).
func optional(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	return value
}

func sessionOf(token *identity.TokenResponse) *Session {
	return &Session{AccessToken: token.AccessToken, AccessTokenExpiresAt: token.AccessTokenExpiresAt, RefreshToken: token.RefreshToken,
		RefreshTokenExpiresAt: token.RefreshTokenExpiresAt, AuthMethods: token.AuthMethods, MfaRequired: token.MfaRequired}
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

// signIn đặt phiên mới từ token identity trả. Đăng nhập đủ (không còn chờ MFA) mà đang chờ liên kết Google/Facebook (spec
// §3.3): khách vừa chứng minh là chủ tài khoản có email trùng, nên liên kết bằng access token mới rồi xoá cookie liên kết; lỗi
// liên kết (hết hạn…) không làm hỏng lần đăng nhập, khách bấm Google lại để thử lại. Phiên còn chờ MFA thì giữ cookie liên kết.
func (server *Server) signIn(ctx context.Context, token *identity.TokenResponse) gen.LoginResult {
	session := sessionOf(token)
	replaceSession(ctx, session)
	result := gen.LoginResult{MfaRequired: session.MfaRequired}
	link := stateFrom(ctx).link
	if link == nil || session.MfaRequired {
		return result
	}
	response, err := server.identity.LinkSocialLoginWithResponse(ctx, identity.SocialLinkRequest{LinkToken: link.Token}, bearer(session))
	linked := err == nil && response.StatusCode() == http.StatusNoContent
	result.Linked = &linked
	deleteCookie(ctx, LinkCookie)
	return result
}

// GetSession cài GET /api/session.
func (server *Server) GetSession(ctx context.Context, _ gen.GetSessionRequestObject) (gen.GetSessionResponseObject, error) {
	state := stateFrom(ctx)
	response := gen.GetSession200JSONResponse{Status: gen.Anonymous}
	switch {
	case state.session == nil:
	case state.session.MfaRequired:
		response.Status = gen.MfaPending
	default:
		response.Status = gen.SignedIn
	}
	if state.link != nil {
		provider := gen.SocialProvider(state.link.Provider)
		response.LinkProvider = &provider
	}
	return response, nil
}

// pageLocale là locale hiển thị của trang: tiền tố URL urlLocale nếu đang bật (theo enabled), bỏ trống là vi.
func pageLocale(urlLocale *string, enabled []messages.Locale) string {
	if urlLocale == nil || *urlLocale == "" {
		return messages.DefaultLocale
	}
	return resolveLocale(*urlLocale, "", "", enabled)
}

// GetUi cài GET /api/ui.
func (server *Server) GetUi(ctx context.Context, request gen.GetUiRequestObject) (gen.GetUiResponseObject, error) {
	enabled := server.messages.Locales(ctx)
	locale := pageLocale(request.Params.Locale, enabled)
	locales := make([]gen.LocaleOption, 0, len(enabled))
	for _, option := range enabled {
		locales = append(locales, gen.LocaleOption{Code: option.Code, Name: option.Name})
	}
	providers := []gen.SocialProvider{}
	for _, provider := range server.oauth.providers() {
		providers = append(providers, gen.SocialProvider(provider))
	}
	return gen.GetUi200JSONResponse{
		Locale: locale, Locales: locales,
		Messages: server.messages.Messages(ctx, locale, messagesNamespace), SocialProviders: providers,
	}, nil
}

// Register cài POST /api/auth/register.
func (server *Server) Register(ctx context.Context, request gen.RegisterRequestObject) (gen.RegisterResponseObject, error) {
	response, err := server.identity.RegisterWithResponse(ctx, identity.RegisterRequest{Email: optional(request.Body.Email),
		Username: optional(request.Body.Username), Password: request.Body.Password, Ip: requestInfoFrom(ctx).clientIP})
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusNoContent); err != nil {
		return nil, err
	}
	return gen.Register204Response{}, nil
}

// VerifyEmail cài POST /api/auth/verify-email.
func (server *Server) VerifyEmail(ctx context.Context, request gen.VerifyEmailRequestObject) (gen.VerifyEmailResponseObject, error) {
	response, err := server.identity.VerifyEmailWithResponse(ctx, identity.VerifyEmailRequest{Email: optional(request.Body.Email),
		Code: optional(request.Body.Code), Token: optional(request.Body.Token)})
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusNoContent); err != nil {
		return nil, err
	}
	return gen.VerifyEmail204Response{}, nil
}

// ResendEmailVerification cài POST /api/auth/resend-email.
func (server *Server) ResendEmailVerification(ctx context.Context, request gen.ResendEmailVerificationRequestObject) (gen.ResendEmailVerificationResponseObject, error) {
	response, err := server.identity.ResendEmailVerificationWithResponse(ctx,
		identity.ResendEmailVerificationRequest{Email: request.Body.Email, Ip: requestInfoFrom(ctx).clientIP})
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusNoContent); err != nil {
		return nil, err
	}
	return gen.ResendEmailVerification204Response{}, nil
}

// Login cài POST /api/auth/login.
func (server *Server) Login(ctx context.Context, request gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	response, err := server.identity.LoginWithResponse(ctx, identity.LoginRequest{
		Identifier: request.Body.Identifier, Password: request.Body.Password, Ip: requestInfoFrom(ctx).clientIP})
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusOK); err != nil {
		return nil, err
	}
	return gen.Login200JSONResponse(server.signIn(ctx, response.JSON200)), nil
}

// VerifyMfa cài POST /api/auth/mfa: chỉ nhận phiên đang chờ MFA (235.93); identity từ chối token thì bỏ phiên.
func (server *Server) VerifyMfa(ctx context.Context, request gen.VerifyMfaRequestObject) (gen.VerifyMfaResponseObject, error) {
	session := currentSession(ctx)
	if session == nil || !session.MfaRequired {
		return nil, ErrUnauthenticated
	}
	response, err := server.identity.VerifyMfaWithResponse(ctx,
		identity.MfaVerifyRequest{Code: request.Body.Code, RefreshToken: &session.RefreshToken}, bearer(session))
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusOK); err != nil {
		if appError, ok := errors.AsType[*apperr.Error](err); ok && appError.Kind == apperr.Unauthorized {
			clearSession(ctx)
		}
		return nil, err
	}
	return gen.VerifyMfa200JSONResponse(server.signIn(ctx, response.JSON200)), nil
}

// RequestLinkCode cài POST /api/auth/link-code.
func (server *Server) RequestLinkCode(ctx context.Context, _ gen.RequestLinkCodeRequestObject) (gen.RequestLinkCodeResponseObject, error) {
	link := stateFrom(ctx).link
	if link == nil {
		return nil, ErrOAuthState
	}
	response, err := server.identity.RequestSocialLinkCodeWithResponse(ctx, identity.SocialLinkRequest{LinkToken: link.Token})
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusNoContent); err != nil {
		return nil, err
	}
	return gen.RequestLinkCode204Response{}, nil
}

// VerifyLink cài POST /api/auth/link-verify: thành công thì mở phiên tài khoản có sẵn và xoá cookie liên kết.
func (server *Server) VerifyLink(ctx context.Context, request gen.VerifyLinkRequestObject) (gen.VerifyLinkResponseObject, error) {
	link := stateFrom(ctx).link
	if link == nil {
		return nil, ErrOAuthState
	}
	response, err := server.identity.VerifySocialLinkWithResponse(ctx, identity.SocialLinkVerifyRequest{LinkToken: link.Token, Code: request.Body.Code})
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusOK); err != nil {
		return nil, err
	}
	session := sessionOf(response.JSON200)
	replaceSession(ctx, session)
	deleteCookie(ctx, LinkCookie)
	return gen.VerifyLink200JSONResponse{MfaRequired: session.MfaRequired}, nil
}

// ForgotPassword cài POST /api/auth/forgot-password.
func (server *Server) ForgotPassword(ctx context.Context, request gen.ForgotPasswordRequestObject) (gen.ForgotPasswordResponseObject, error) {
	response, err := server.identity.ForgotPasswordWithResponse(ctx,
		identity.ForgotPasswordRequest{Email: request.Body.Email, Ip: requestInfoFrom(ctx).clientIP})
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusNoContent); err != nil {
		return nil, err
	}
	return gen.ForgotPassword204Response{}, nil
}

// ResetPassword cài POST /api/auth/reset-password.
func (server *Server) ResetPassword(ctx context.Context, request gen.ResetPasswordRequestObject) (gen.ResetPasswordResponseObject, error) {
	response, err := server.identity.ResetPasswordWithResponse(ctx,
		identity.ResetPasswordRequest{Token: request.Body.Token, Password: request.Body.Password})
	if err != nil {
		return nil, callFailed(err)
	}
	if err := expect(response.StatusCode(), response.Body, http.StatusNoContent); err != nil {
		return nil, err
	}
	return gen.ResetPassword204Response{}, nil
}

// Logout cài POST /api/auth/logout: thu hồi phiên ở identity (lỗi bỏ qua vì khách đã yêu cầu thoát, refresh token tự hết hạn)
// và xoá cookie.
func (server *Server) Logout(ctx context.Context, _ gen.LogoutRequestObject) (gen.LogoutResponseObject, error) {
	if session := currentSession(ctx); session != nil {
		_, _ = server.identity.LogoutWithResponse(ctx, identity.RefreshRequest{RefreshToken: session.RefreshToken})
	}
	clearSession(ctx)
	return gen.Logout204Response{}, nil
}
