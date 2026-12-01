package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strings"

	"minibox/bff/shop/internal/api/gen"
	"minibox/bff/shop/internal/clients/identity"
)

// OAuthConfig là cấu hình đăng nhập Google/Facebook (spec §3.3).
type OAuthConfig struct {
	// GoogleClientID, FacebookClientID là client id công khai của app OAuth theo môi trường; rỗng thì provider đó tắt.
	GoogleClientID   string
	FacebookClientID string
	// Fake bật trang provider giả /api/auth/oauth/fake cho dev/e2e (identity phải bật provider fake; production không cho).
	Fake bool
}

type oauthEndpoint struct {
	authorize string
	scope     string
}

var oauthEndpoints = map[string]oauthEndpoint{
	"google":   {authorize: "https://accounts.google.com/o/oauth2/v2/auth", scope: "openid email"},
	"facebook": {authorize: "https://www.facebook.com/v21.0/dialog/oauth", scope: "email"},
}

// localePattern là dạng locale BCP 47 nhận từ query (để dựng đường dẫn quay về, chặn chèn đường dẫn).
var localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// clientID trả client id của provider ("fake" khi bật provider giả), rỗng khi provider tắt.
func (config OAuthConfig) clientID(provider string) string {
	if config.Fake {
		return "fake"
	}
	switch provider {
	case "google":
		return config.GoogleClientID
	case "facebook":
		return config.FacebookClientID
	}
	return ""
}

// providers trả provider đang bật theo thứ tự hiển thị.
func (config OAuthConfig) providers() []string {
	var enabled []string
	for _, provider := range []string{"google", "facebook"} {
		if config.clientID(provider) != "" {
			enabled = append(enabled, provider)
		}
	}
	return enabled
}

// localePath là đường dẫn path theo locale: vi ở gốc, locale khác có tiền tố /<locale>.
func localePath(locale, path string) string {
	switch {
	case locale == "vi":
		return path
	case path == "/":
		return "/" + locale
	default:
		return "/" + locale + path
	}
}

func (server *Server) redirectURI(provider string) string {
	return server.origin + "/api/auth/oauth/" + provider + "/callback"
}

func randomToken(size int) string {
	value := make([]byte, size)
	_, _ = rand.Read(value) // crypto/rand.Read không trả lỗi (Go ≥ 1.24)
	return base64.RawURLEncoding.EncodeToString(value)
}

// pkceChallenge là code challenge S256 (RFC 7636): base64url(SHA-256(verifier)).
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// StartOAuth cài GET /api/auth/oauth/{provider}: sinh state và PKCE verifier mới, giữ trong OAuthCookie, chuyển trình duyệt
// sang trang đồng ý của provider. Provider chưa bật → 404.
func (server *Server) StartOAuth(ctx context.Context, request gen.StartOAuthRequestObject) (gen.StartOAuthResponseObject, error) {
	clientID := server.oauth.clientID(request.Provider)
	endpoint, known := oauthEndpoints[request.Provider]
	if !known || clientID == "" {
		return nil, ErrNotFound
	}
	locale := "vi"
	if request.Params.Locale != nil && localePattern.MatchString(*request.Params.Locale) {
		locale = *request.Params.Locale
	}
	flow := oauthFlow{Provider: request.Provider, State: randomToken(16), Verifier: randomToken(32), Locale: locale}
	if err := server.setShortCookie(ctx, OAuthCookie, flow); err != nil {
		return nil, err
	}
	authorize := endpoint.authorize
	if server.oauth.Fake {
		authorize = server.origin + "/api/auth/oauth/fake"
	}
	query := url.Values{
		"client_id": {clientID}, "redirect_uri": {server.redirectURI(request.Provider)}, "response_type": {"code"},
		"scope": {endpoint.scope}, "state": {flow.State}, "code_challenge": {pkceChallenge(flow.Verifier)}, "code_challenge_method": {"S256"},
	}
	return gen.StartOAuth302Response{Headers: gen.StartOAuth302ResponseHeaders{Location: authorize + "?" + query.Encode()}}, nil
}

// FinishOAuth cài GET /api/auth/oauth/{provider}/callback: kiểm state với OAuthCookie, gửi code + PKCE verifier cho identity,
// ghi phiên rồi về trang chủ (hoặc bước MFA). Email đã có tài khoản thì không tự gộp (spec §3.3): giữ link token trong
// LinkCookie rồi sang trang liên kết. Lỗi về /login?error=<mã>: oauth_state (cookie/state không khớp, hết hạn), oauth_denied
// (khách từ chối), còn lại mã của identity. OAuthCookie bị xoá trong mọi trường hợp.
func (server *Server) FinishOAuth(ctx context.Context, request gen.FinishOAuthRequestObject) (gen.FinishOAuthResponseObject, error) {
	flow := stateFrom(ctx).flow
	deleteCookie(ctx, OAuthCookie)
	locale := "vi"
	if flow != nil {
		locale = flow.Locale
	}
	goTo := func(path string) gen.FinishOAuthResponseObject {
		return gen.FinishOAuth303Response{Headers: gen.FinishOAuth303ResponseHeaders{Location: server.origin + localePath(locale, path)}}
	}
	fail := func(code string) gen.FinishOAuthResponseObject { return goTo("/login?error=" + url.QueryEscape(code)) }

	state := ""
	if request.Params.State != nil {
		state = *request.Params.State
	}
	if flow == nil || flow.Provider != request.Provider || subtle.ConstantTimeCompare([]byte(flow.State), []byte(state)) != 1 {
		return fail(ErrOAuthState.Code), nil
	}
	if request.Params.Code == nil || *request.Params.Code == "" {
		return fail("oauth_denied"), nil
	}
	response, err := server.identity.SocialLoginWithResponse(ctx, identity.SocialLoginRequest{Provider: flow.Provider,
		Code: *request.Params.Code, CodeVerifier: flow.Verifier, RedirectUri: server.redirectURI(flow.Provider)})
	if err != nil {
		return nil, callFailed(err)
	}
	if response.JSON200 == nil {
		problem := response.ApplicationproblemJSONDefault
		if problem == nil {
			return fail("unknown"), nil
		}
		if problem.Code == "Identity.SocialEmailTaken" && problem.Details != nil && len(*problem.Details) > 0 {
			if err := server.setShortCookie(ctx, LinkCookie, socialLink{Token: (*problem.Details)[0], Provider: flow.Provider}); err != nil {
				return nil, err
			}
			return goTo("/login/link"), nil
		}
		return fail(problem.Code), nil
	}
	session := sessionOf(response.JSON200)
	replaceSession(ctx, session)
	if session.MfaRequired {
		return goTo("/login/mfa"), nil
	}
	return goTo("/"), nil
}

// fakeCode dựng code giả theo định dạng provider fake của identity (JSON PascalCase, base64url, tiền tố "fake.").
func fakeCode(email, challenge string) string {
	payload, _ := json.Marshal(map[string]any{"Subject": "fake-" + email, "Email": email, "EmailVerified": true, "Challenge": challenge})
	return "fake." + base64.RawURLEncoding.EncodeToString(payload)
}

// FakeOAuthProvider cài GET /api/auth/oauth/fake (chỉ khi OAuthConfig.Fake): hỏi email, rồi chuyển về redirect_uri với code
// giả mang PKCE challenge và state, như Google/Facebook làm sau khi khách đồng ý. redirect_uri phải là callback của shop.
func (server *Server) FakeOAuthProvider(_ context.Context, request gen.FakeOAuthProviderRequestObject) (gen.FakeOAuthProviderResponseObject, error) {
	if !server.oauth.Fake {
		return nil, ErrNotFound
	}
	value := func(field *string) string {
		if field == nil {
			return ""
		}
		return *field
	}
	redirectURI, state, challenge := value(request.Params.RedirectUri), value(request.Params.State), value(request.Params.CodeChallenge)
	back, err := url.Parse(redirectURI)
	if err != nil || !strings.HasPrefix(redirectURI, server.origin+"/api/auth/oauth/") {
		return nil, ErrBadRedirect
	}
	if email := strings.ToLower(strings.TrimSpace(value(request.Params.Email))); email != "" {
		query := back.Query()
		query.Set("code", fakeCode(email, challenge))
		query.Set("state", state)
		back.RawQuery = query.Encode()
		return gen.FakeOAuthProvider303Response{Headers: gen.FakeOAuthProvider303ResponseHeaders{Location: back.String()}}, nil
	}
	var page strings.Builder
	page.WriteString(`<!doctype html><meta charset="utf-8"><title>Provider giả</title><form method="get"><p>Provider giả (dev) — email trả về:</p>`)
	for name, field := range map[string]string{"redirect_uri": redirectURI, "state": state, "code_challenge": challenge} {
		page.WriteString(`<input type="hidden" name="` + name + `" value="` + html.EscapeString(field) + `">`)
	}
	page.WriteString(`<input name="email" type="email" required autofocus aria-label="Email"> <button>Đồng ý</button></form>`)
	body := page.String()
	return gen.FakeOAuthProvider200TexthtmlResponse{Body: bytes.NewReader([]byte(body)), ContentLength: int64(len(body))}, nil
}
