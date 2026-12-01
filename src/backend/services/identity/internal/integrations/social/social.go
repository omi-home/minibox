// Package social cài app.ExternalIdentityProvider (spec §3.3, §7.3): Google OpenID Connect, Facebook Login và fake cho dev/test.
// Đổi authorization code + PKCE verifier lấy danh tính; không retry (code dùng một lần). Production từ chối fake ở cmd.
// ponytail: chỉ timeout, chưa circuit breaker — lỗi thì khách thử lại; thêm khi provider chập chờn thật.
package social

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"minibox/services/identity/internal/app"
)

// maxResponseBytes chặn phản hồi provider bất thường lớn.
const maxResponseBytes = 1 << 20

// NewHTTPClient tạo client dùng chung cho provider thật, timeout 10 giây.
func NewHTTPClient() *http.Client { return &http.Client{Timeout: 10 * time.Second} }

// oauthProvider là luồng chung: POST form tới endpoint token lấy access_token, GET thông tin người dùng bằng Bearer.
type oauthProvider struct {
	name, tokenURL, userURL string
	clientID, clientSecret  string
	httpClient              *http.Client
	readUser                func(body []byte) (app.ExternalIdentity, bool)
}

// Name trả mã provider.
func (provider *oauthProvider) Name() string { return provider.name }

// Exchange đổi code lấy danh tính; mọi lỗi (provider từ chối, mạng, JSON hỏng) trả ok = false.
func (provider *oauthProvider) Exchange(ctx context.Context, code, codeVerifier, redirectURI string) (app.ExternalIdentity, bool) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {codeVerifier},
		"redirect_uri": {redirectURI}, "client_id": {provider.clientID}, "client_secret": {provider.clientSecret}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, provider.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return app.ExternalIdentity{}, false
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if !provider.call(request, &token) || token.AccessToken == "" {
		return app.ExternalIdentity{}, false
	}
	userRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, provider.userURL, nil)
	if err != nil {
		return app.ExternalIdentity{}, false
	}
	userRequest.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var body json.RawMessage
	if !provider.call(userRequest, &body) {
		return app.ExternalIdentity{}, false
	}
	return provider.readUser(body)
}

// call gửi request, trả true khi 2xx và thân JSON đọc được vào target.
func (provider *oauthProvider) call(request *http.Request, target any) bool {
	response, err := provider.httpClient.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	return err == nil && json.Unmarshal(body, target) == nil
}

// NewGoogle tạo provider Google OpenID Connect: danh tính lấy từ userinfo qua TLS tới Google (sub, email, email_verified) nên
// không cần tự kiểm chữ ký id_token. clientID/clientSecret theo môi trường (secret từ Docker secret).
func NewGoogle(httpClient *http.Client, clientID, clientSecret string) app.ExternalIdentityProvider {
	return &oauthProvider{name: "google", tokenURL: "https://oauth2.googleapis.com/token",
		userURL: "https://openidconnect.googleapis.com/v1/userinfo", clientID: clientID, clientSecret: clientSecret, httpClient: httpClient,
		readUser: func(body []byte) (app.ExternalIdentity, bool) {
			var user struct {
				Subject       string `json:"sub"`
				Email         string `json:"email"`
				EmailVerified bool   `json:"email_verified"`
			}
			if json.Unmarshal(body, &user) != nil || user.Subject == "" {
				return app.ExternalIdentity{}, false
			}
			return app.ExternalIdentity{Subject: user.Subject, Email: user.Email, EmailVerified: user.EmailVerified}, true
		}}
}

// facebookGraph là gốc Graph API.
const facebookGraph = "https://graph.facebook.com/v21.0"

// NewFacebook tạo provider Facebook Login: Graph API /me chỉ trả email chính đã xác nhận nên coi email trả về là đã xác minh.
func NewFacebook(httpClient *http.Client, clientID, clientSecret string) app.ExternalIdentityProvider {
	return &oauthProvider{name: "facebook", tokenURL: facebookGraph + "/oauth/access_token", userURL: facebookGraph + "/me?fields=id,email",
		clientID: clientID, clientSecret: clientSecret, httpClient: httpClient,
		readUser: func(body []byte) (app.ExternalIdentity, bool) {
			var user struct {
				ID    string `json:"id"`
				Email string `json:"email"`
			}
			if json.Unmarshal(body, &user) != nil || user.ID == "" {
				return app.ExternalIdentity{}, false
			}
			return app.ExternalIdentity{Subject: user.ID, Email: user.Email, EmailVerified: user.Email != ""}, true
		}}
}

// Fake là provider giả cho dev/test: code do FakeCode dựng, tự mang danh tính và PKCE challenge; kiểm verifier như provider thật.
// Định dạng code khớp fakeCode của BFF shop (JSON PascalCase, base64url, tiền tố "fake.").
type Fake struct {
	name string
}

// NewFake tạo provider giả đóng vai provider name.
func NewFake(name string) *Fake { return &Fake{name: name} }

// fakeCodePayload là nội dung code giả.
type fakeCodePayload struct {
	Subject       string `json:"Subject"`
	Email         string `json:"Email"`
	EmailVerified bool   `json:"EmailVerified"`
	Challenge     string `json:"Challenge"`
}

// FakeCode dựng code giả như provider trả sau khi người dùng đồng ý, cho subject/email và PKCE codeVerifier mà BFF sẽ gửi kèm.
func FakeCode(subject, email, codeVerifier string, emailVerified bool) string {
	payload, _ := json.Marshal(fakeCodePayload{Subject: subject, Email: email, EmailVerified: emailVerified, Challenge: PKCEChallenge(codeVerifier)})
	return "fake." + base64.RawURLEncoding.EncodeToString(payload)
}

// PKCEChallenge tính code challenge S256: base64url(SHA-256(verifier)).
func PKCEChallenge(codeVerifier string) string {
	hash := sha256.Sum256([]byte(codeVerifier))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

// Name trả mã provider mà fake đóng vai.
func (fake *Fake) Name() string { return fake.name }

// Exchange đọc danh tính trong code giả; ok = false khi code sai dạng hoặc challenge không khớp codeVerifier.
func (fake *Fake) Exchange(_ context.Context, code, codeVerifier, _ string) (app.ExternalIdentity, bool) {
	encoded, isFake := strings.CutPrefix(code, "fake.")
	if !isFake {
		return app.ExternalIdentity{}, false
	}
	content, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(encoded, "="))
	var payload fakeCodePayload
	if err != nil || json.Unmarshal(content, &payload) != nil || payload.Subject == "" || payload.Challenge != PKCEChallenge(codeVerifier) {
		return app.ExternalIdentity{}, false
	}
	return app.ExternalIdentity{Subject: payload.Subject, Email: payload.Email, EmailVerified: payload.EmailVerified}, true
}
