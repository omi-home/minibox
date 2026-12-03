package api_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"minibox/bff/shop/internal/api"
	"minibox/bff/shop/internal/clients/catalog"
	"minibox/bff/shop/internal/clients/content"
	"minibox/bff/shop/internal/clients/identity"
	"minibox/bff/shop/internal/clients/localization"
	"minibox/bff/shop/internal/integrations/messages"
)

const origin = "https://minibox.test"

var now = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

// upstream giả lập identity và localization (chung một server); handler đặt theo test, mọi request được ghi lại.
type upstream struct {
	mutex    sync.Mutex
	handlers map[string]http.HandlerFunc
	requests []*recorded
}

type recorded struct {
	path   string
	query  string
	header http.Header
	body   map[string]any
}

func (fake *upstream) on(pattern string, handler http.HandlerFunc) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.handlers[pattern] = handler
}

func (fake *upstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	fake.mutex.Lock()
	handler, ok := fake.handlers[r.Method+" "+r.URL.Path]
	fake.requests = append(fake.requests, &recorded{path: r.URL.Path, query: r.URL.RawQuery, header: r.Header.Clone(), body: body})
	fake.mutex.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, problem(404, "not_found", ""))
		return
	}
	handler(w, r)
}

// last trả request gần nhất tới path, nil nếu không có.
func (fake *upstream) last(path string) *recorded {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	for i := len(fake.requests) - 1; i >= 0; i-- {
		if fake.requests[i].path == path {
			return fake.requests[i]
		}
	}
	return nil
}

// lastURL trả path?query của request gần nhất tới path, rỗng nếu không có.
func (fake *upstream) lastURL(path string) string {
	request := fake.last(path)
	if request == nil {
		return ""
	}
	return request.path + "?" + request.query
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	contentType := "application/json"
	if status >= 400 {
		contentType = "application/problem+json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func problem(status int, code, detail string) map[string]any {
	return map[string]any{"type": "urn:minibox:error:" + code, "title": code, "status": status, "code": code, "detail": detail}
}

func token(name string, mfaRequired bool) map[string]any {
	return map[string]any{
		"accessToken": "access-" + name, "accessTokenExpiresAt": now.Add(5 * time.Minute),
		"refreshToken": "refresh-" + name, "refreshTokenExpiresAt": now.Add(8 * time.Hour), "authMethods": []string{"pwd"}, "mfaRequired": mfaRequired,
	}
}

func replyToken(name string, mfaRequired bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, token(name, mfaRequired)) }
}

func noContent(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

type harness struct {
	upstream *upstream
	handler  http.Handler
	sealer   *api.Sealer
}

func newHarness(t *testing.T, oauth api.OAuthConfig) *harness {
	t.Helper()
	fake := &upstream{handlers: map[string]http.HandlerFunc{}}
	fake.on("GET /locales", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, []map[string]any{{"code": "vi", "name": "Tiếng Việt", "fallbackCode": nil}, {"code": "en", "name": "English", "fallbackCode": "vi"}})
	})
	fake.on("GET /messages/en/shop", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"locale": "en", "namespace": "shop", "messages": map[string]string{
			"home.title": "Welcome", "auth.error.Identity.InvalidCredentials": "Wrong email or password."}})
	})
	fake.on("GET /messages/vi/shop", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"locale": "vi", "namespace": "shop", "messages": map[string]string{"home.title": "Chào mừng"}})
	})
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	identityClient, err := identity.NewClientWithResponses(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	catalogClient, err := catalog.NewClientWithResponses(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	localizationClient, err := localization.NewClientWithResponses(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	contentClient, err := content.NewClientWithResponses(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := api.NewSealer(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return now }
	handler, err := api.NewServer(api.Config{Identity: identityClient, Catalog: catalogClient, Content: contentClient, Localization: localizationClient,
		Messages: messages.NewCache(localizationClient, time.Minute, clock),
		Sealer:   sealer, Origin: origin, OAuth: oauth, Now: clock}).Handler()
	if err != nil {
		t.Fatal(err)
	}
	return &harness{upstream: fake, handler: handler, sealer: sealer}
}

type call struct {
	method  string
	path    string
	body    any
	cookies []*http.Cookie
	header  map[string]string
}

func (harness *harness) do(t *testing.T, request call) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if request.body != nil {
		raw, err := json.Marshal(request.body)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(request.method, request.path, body)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if request.method != http.MethodGet {
		r.Header.Set("Origin", origin)
	}
	for name, value := range request.header {
		r.Header.Set(name, value)
	}
	for _, cookie := range request.cookies {
		r.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	harness.handler.ServeHTTP(recorder, r)
	return recorder
}

func (harness *harness) sealed(t *testing.T, name string, data any) *http.Cookie {
	t.Helper()
	value, err := harness.sealer.Seal(name, data)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: name, Value: value}
}

func (harness *harness) sessionCookie(t *testing.T, name string, mfaRequired bool) *http.Cookie {
	t.Helper()
	return harness.sealed(t, api.SessionCookie, api.Session{AccessToken: "access-" + name, AccessTokenExpiresAt: now.Add(5 * time.Minute),
		RefreshToken: "refresh-" + name, RefreshTokenExpiresAt: now.Add(8 * time.Hour), AuthMethods: []string{"pwd"}, MfaRequired: mfaRequired})
}

func (harness *harness) linkCookie(t *testing.T) *http.Cookie {
	t.Helper()
	return harness.sealed(t, api.LinkCookie, map[string]string{"token": "link-token", "provider": "google"})
}

// cookieOf trả Set-Cookie tên name của response, nil khi không có.
func cookieOf(recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func deleted(recorder *httptest.ResponseRecorder, name string) bool {
	cookie := cookieOf(recorder, name)
	return cookie != nil && cookie.MaxAge < 0
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatalf("thân không phải JSON: %v (%s)", err, recorder.Body.String())
	}
	return value
}

func (harness *harness) sessionStatus(t *testing.T, cookies ...*http.Cookie) map[string]any {
	t.Helper()
	return decode[map[string]any](t, harness.do(t, call{method: http.MethodGet, path: "/api/session", cookies: cookies}))
}

func Test_ac247_1_dang_ky_chuyen_sang_identity_IP_lay_tu_X_Forwarded_For(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/register", noContent)
	recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/register",
		body:   map[string]any{"email": "khach@minibox.test", "username": " ", "password": "mat-khau-dai"},
		header: map[string]string{"X-Forwarded-For": "6.6.6.6, 1.2.3.4"}})
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("mã %d: %s", recorder.Code, recorder.Body)
	}
	sent := harness.upstream.last("/auth/register").body
	if sent["ip"] != "1.2.3.4" || sent["email"] != "khach@minibox.test" || sent["username"] != nil || sent["password"] != "mat-khau-dai" {
		t.Fatalf("gửi identity: %v", sent)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("thiếu Cache-Control: no-store")
	}
}

func Test_ac247_1_loi_identity_tra_code_giu_ma_HTTP_dich_theo_locale_khong_lo_details(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/login", func(w http.ResponseWriter, _ *http.Request) {
		body := problem(422, "Identity.InvalidCredentials", "Sai mật khẩu")
		body["details"] = []string{"nội bộ"}
		writeJSON(w, 422, body)
	})
	recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/login",
		body: map[string]string{"identifier": "khach", "password": "sai"}, header: map[string]string{"Accept-Language": "en-US,en;q=0.9"}})
	got := decode[map[string]any](t, recorder)
	if recorder.Code != 422 || got["code"] != "Identity.InvalidCredentials" || got["detail"] != "Wrong email or password." || got["details"] != nil {
		t.Fatalf("mã %d: %v", recorder.Code, got)
	}
	if cookieOf(recorder, api.SessionCookie) != nil {
		t.Fatal("sai mật khẩu không được đụng cookie phiên (595.43)")
	}
}

func Test_ac247_2_xac_minh_email_bang_token_hoac_email_va_ma(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/email/verify", noContent)
	for _, body := range []map[string]any{{"token": "tok"}, {"email": "a@b.vn", "code": "123456"}} {
		if recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/verify-email", body: body}); recorder.Code != http.StatusNoContent {
			t.Fatalf("%v: mã %d", body, recorder.Code)
		}
		sent := harness.upstream.last("/auth/email/verify").body
		if sent["token"] != body["token"] || sent["email"] != body["email"] || sent["code"] != body["code"] {
			t.Fatalf("gửi identity: %v", sent)
		}
	}
}

func Test_ac247_1_dang_nhap_dat_cookie_phien_httpOnly_Secure_Lax_khong_tra_token(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/login", replyToken("khach", false))
	recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/login", body: map[string]string{"identifier": "khach", "password": "x"}})
	cookie := cookieOf(recorder, api.SessionCookie)
	if recorder.Code != 200 || cookie == nil || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Fatalf("mã %d, cookie %+v", recorder.Code, cookie)
	}
	if strings.Contains(recorder.Body.String(), "access-khach") || decode[map[string]any](t, recorder)["mfaRequired"] != false {
		t.Fatalf("thân: %s", recorder.Body)
	}
	if status := harness.sessionStatus(t, cookie); status["status"] != "signed_in" {
		t.Fatalf("phiên: %v", status)
	}
}

func Test_ac247_4_khach_bat_MFA_phien_cho_MFA_chua_dang_nhap_nhap_ma_dung_moi_du(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/login", replyToken("cho", true))
	harness.upstream.on("POST /auth/mfa/verify", replyToken("du", false))
	login := harness.do(t, call{method: http.MethodPost, path: "/api/auth/login", body: map[string]string{"identifier": "khach", "password": "x"}})
	pending := cookieOf(login, api.SessionCookie)
	if decode[map[string]any](t, login)["mfaRequired"] != true || harness.sessionStatus(t, pending)["status"] != "mfa_pending" {
		t.Fatal("đăng nhập mật khẩu phải chỉ cho phiên chờ MFA")
	}
	mfa := harness.do(t, call{method: http.MethodPost, path: "/api/auth/mfa", body: map[string]string{"code": "123456"}, cookies: []*http.Cookie{pending}})
	sent := harness.upstream.last("/auth/mfa/verify")
	if mfa.Code != 200 || sent.header.Get("Authorization") != "Bearer access-cho" || sent.body["refreshToken"] != "refresh-cho" {
		t.Fatalf("mã %d, gửi %v", mfa.Code, sent)
	}
	if harness.sessionStatus(t, cookieOf(mfa, api.SessionCookie))["status"] != "signed_in" {
		t.Fatal("nhập mã đúng phải đủ phiên")
	}
}

func Test_ac247_4_nhap_ma_MFA_khi_khong_co_phien_cho_MFA_tra_401_khong_goi_identity(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	type testCase struct {
		name    string
		cookies []*http.Cookie
	}
	for _, testCase := range []testCase{
		{name: "không có phiên"},
		{name: "phiên đã đăng nhập đủ (235.93)", cookies: []*http.Cookie{harness.sessionCookie(t, "du", false)}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/mfa", body: map[string]string{"code": "1"}, cookies: testCase.cookies})
			if recorder.Code != 401 || decode[map[string]any](t, recorder)["code"] != "unauthenticated" || harness.upstream.last("/auth/mfa/verify") != nil {
				t.Fatalf("mã %d: %s", recorder.Code, recorder.Body)
			}
		})
	}
}

func Test_ac247_5_quen_mat_khau_IP_tu_header_va_dat_lai_bang_token(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/password/forgot", noContent)
	harness.upstream.on("POST /auth/password/reset", noContent)
	forgot := harness.do(t, call{method: http.MethodPost, path: "/api/auth/forgot-password", body: map[string]string{"email": "a@b.vn"},
		header: map[string]string{"X-Forwarded-For": "1.2.3.4"}})
	reset := harness.do(t, call{method: http.MethodPost, path: "/api/auth/reset-password", body: map[string]string{"token": "tok", "password": "moi-dai-hon"}})
	if forgot.Code != 204 || reset.Code != 204 || harness.upstream.last("/auth/password/forgot").body["ip"] != "1.2.3.4" ||
		harness.upstream.last("/auth/password/reset").body["token"] != "tok" {
		t.Fatalf("mã %d/%d", forgot.Code, reset.Code)
	}
}

func TestDangXuatThuHoiRefreshTokenVaXoaCookieDuIdentityLoi(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/logout", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/logout", body: map[string]any{}, cookies: []*http.Cookie{harness.sessionCookie(t, "khach", false)}})
	if recorder.Code != 204 || !deleted(recorder, api.SessionCookie) || harness.upstream.last("/auth/logout").body["refreshToken"] != "refresh-khach" {
		t.Fatalf("mã %d", recorder.Code)
	}
}

func TestChongCSRFVaThanQuaLonKhongGoiIdentity(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/login", replyToken("khach", false))
	type testCase struct {
		name   string
		header map[string]string
		body   any
		status int
		code   string
	}
	for _, testCase := range []testCase{
		{name: "sai Origin", header: map[string]string{"Origin": "https://evil.test"}, body: map[string]string{"identifier": "a", "password": "b"}, status: 403, code: "bad_origin"},
		{name: "thân > 8 KiB (235.95)", body: map[string]string{"identifier": strings.Repeat("a", 9000), "password": "b"}, status: 400, code: "request.invalid"},
		{name: "thiếu trường bắt buộc", body: map[string]string{"identifier": "a"}, status: 400, code: "request.invalid"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/login", body: testCase.body, header: testCase.header})
			if recorder.Code != testCase.status || decode[map[string]any](t, recorder)["code"] != testCase.code || harness.upstream.last("/auth/login") != nil {
				t.Fatalf("mã %d: %s", recorder.Code, recorder.Body)
			}
		})
	}
}

func Test_ac248_3_gui_ma_lien_ket_lay_link_token_tu_cookie_thieu_cookie_la_oauth_state(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/social/link/code", noContent)
	missing := harness.do(t, call{method: http.MethodPost, path: "/api/auth/link-code"})
	if missing.Code != 400 || decode[map[string]any](t, missing)["code"] != "oauth_state" || harness.upstream.last("/auth/social/link/code") != nil {
		t.Fatalf("thiếu cookie: mã %d", missing.Code)
	}
	sent := harness.do(t, call{method: http.MethodPost, path: "/api/auth/link-code", cookies: []*http.Cookie{harness.linkCookie(t)}})
	if sent.Code != 204 || harness.upstream.last("/auth/social/link/code").body["linkToken"] != "link-token" {
		t.Fatalf("mã %d", sent.Code)
	}
	if status := harness.sessionStatus(t, harness.linkCookie(t)); status["linkProvider"] != "google" || status["status"] != "anonymous" {
		t.Fatalf("phiên: %v", status)
	}
}

func Test_ac248_3_nhap_dung_ma_lien_ket_mo_phien_va_xoa_cookie_lien_ket(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/social/link/verify", replyToken("cu", false))
	recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/link-verify", body: map[string]string{"code": "123456"},
		cookies: []*http.Cookie{harness.linkCookie(t)}})
	sent := harness.upstream.last("/auth/social/link/verify").body
	if recorder.Code != 200 || sent["linkToken"] != "link-token" || sent["code"] != "123456" || cookieOf(recorder, api.SessionCookie) == nil || !deleted(recorder, api.LinkCookie) {
		t.Fatalf("mã %d, gửi %v", recorder.Code, sent)
	}
}

func Test_ac248_3_dang_nhap_tai_khoan_cu_khi_cho_lien_ket_thi_lien_ket_bang_token_moi(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/login", replyToken("cu", false))
	harness.upstream.on("POST /auth/social/link", noContent)
	recorder := harness.do(t, call{method: http.MethodPost, path: "/api/auth/login", body: map[string]string{"identifier": "a", "password": "b"},
		cookies: []*http.Cookie{harness.linkCookie(t)}})
	linked := harness.upstream.last("/auth/social/link")
	result := decode[map[string]any](t, recorder)
	if result["linked"] != true || linked.header.Get("Authorization") != "Bearer access-cu" || linked.body["linkToken"] != "link-token" || !deleted(recorder, api.LinkCookie) {
		t.Fatalf("kết quả %v", result)
	}
}

func Test_ac248_3_tai_khoan_cu_bat_MFA_lien_ket_sau_khi_nhap_ma(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/login", replyToken("cho", true))
	harness.upstream.on("POST /auth/mfa/verify", replyToken("du", false))
	harness.upstream.on("POST /auth/social/link", noContent)
	login := harness.do(t, call{method: http.MethodPost, path: "/api/auth/login", body: map[string]string{"identifier": "a", "password": "b"},
		cookies: []*http.Cookie{harness.linkCookie(t)}})
	if harness.upstream.last("/auth/social/link") != nil || cookieOf(login, api.LinkCookie) != nil {
		t.Fatal("chưa nhập mã MFA thì chưa liên kết, giữ cookie liên kết")
	}
	mfa := harness.do(t, call{method: http.MethodPost, path: "/api/auth/mfa", body: map[string]string{"code": "1"},
		cookies: []*http.Cookie{cookieOf(login, api.SessionCookie), harness.linkCookie(t)}})
	if decode[map[string]any](t, mfa)["linked"] != true || harness.upstream.last("/auth/social/link").header.Get("Authorization") != "Bearer access-du" {
		t.Fatalf("mfa: %s", mfa.Body)
	}
}

var google = api.OAuthConfig{GoogleClientID: "google-client"}

func Test_ac248_1_bat_dau_chuyen_sang_Google_PKCE_S256_verifier_chi_trong_cookie(t *testing.T) {
	harness := newHarness(t, google)
	recorder := harness.do(t, call{method: http.MethodGet, path: "/api/auth/oauth/google?locale=en"})
	location, err := url.Parse(recorder.Header().Get("Location"))
	if recorder.Code != http.StatusFound || err != nil || location.Host != "accounts.google.com" {
		t.Fatalf("mã %d, Location %q", recorder.Code, recorder.Header().Get("Location"))
	}
	query := location.Query()
	cookie := cookieOf(recorder, api.OAuthCookie)
	if query.Get("client_id") != "google-client" || query.Get("code_challenge_method") != "S256" || query.Get("redirect_uri") != origin+"/api/auth/oauth/google/callback" ||
		query.Get("state") == "" || cookie == nil || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != 600 {
		t.Fatalf("query %v, cookie %+v", query, cookie)
	}
	var flow struct{ State, Verifier, Locale string }
	if !harness.sealer.Open(api.OAuthCookie, cookie.Value, &flow) || flow.State != query.Get("state") || flow.Locale != "en" {
		t.Fatalf("luồng %+v", flow)
	}
	if strings.Contains(location.String(), flow.Verifier) || query.Get("code_challenge") == flow.Verifier {
		t.Fatal("verifier không được ra URL")
	}
}

func (harness *harness) flowCookie(t *testing.T, provider, locale string) *http.Cookie {
	t.Helper()
	return harness.sealed(t, api.OAuthCookie, map[string]string{"provider": provider, "state": "state-1", "verifier": "verifier-1", "locale": locale})
}

func Test_ac248_1_provider_chuyen_ve_gui_code_va_verifier_ghi_phien_ve_dung_locale(t *testing.T) {
	harness := newHarness(t, google)
	harness.upstream.on("POST /auth/social/login", replyToken("google", false))
	recorder := harness.do(t, call{method: http.MethodGet, path: "/api/auth/oauth/google/callback?code=c1&state=state-1",
		cookies: []*http.Cookie{harness.flowCookie(t, "google", "en")}})
	sent := harness.upstream.last("/auth/social/login").body
	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != origin+"/en" || cookieOf(recorder, api.SessionCookie) == nil || !deleted(recorder, api.OAuthCookie) {
		t.Fatalf("mã %d, Location %q", recorder.Code, recorder.Header().Get("Location"))
	}
	if sent["code"] != "c1" || sent["codeVerifier"] != "verifier-1" || sent["provider"] != "google" || sent["redirectUri"] != origin+"/api/auth/oauth/google/callback" {
		t.Fatalf("gửi identity: %v", sent)
	}
}

func TestCallbackTuChoiKhiStateLechThieuCookieKhacProviderKhachTuChoiLaOauthDenied(t *testing.T) {
	harness := newHarness(t, google)
	type testCase struct {
		name     string
		path     string
		cookies  []*http.Cookie
		location string
	}
	for _, testCase := range []testCase{
		{name: "state lệch", path: "/api/auth/oauth/google/callback?code=c&state=khac", cookies: []*http.Cookie{harness.flowCookie(t, "google", "vi")}, location: "/login?error=oauth_state"},
		{name: "thiếu cookie", path: "/api/auth/oauth/google/callback?code=c&state=state-1", location: "/login?error=oauth_state"},
		{name: "khác provider", path: "/api/auth/oauth/google/callback?code=c&state=state-1", cookies: []*http.Cookie{harness.flowCookie(t, "facebook", "vi")}, location: "/login?error=oauth_state"},
		{name: "khách từ chối", path: "/api/auth/oauth/google/callback?error=access_denied&state=state-1", cookies: []*http.Cookie{harness.flowCookie(t, "google", "vi")}, location: "/login?error=oauth_denied"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := harness.do(t, call{method: http.MethodGet, path: testCase.path, cookies: testCase.cookies})
			if recorder.Header().Get("Location") != origin+testCase.location || harness.upstream.last("/auth/social/login") != nil || cookieOf(recorder, api.SessionCookie) != nil {
				t.Fatalf("mã %d, Location %q", recorder.Code, recorder.Header().Get("Location"))
			}
		})
	}
}

func Test_ac248_2_email_da_co_tai_khoan_sang_trang_lien_ket_token_chi_trong_cookie_ma_hoa(t *testing.T) {
	harness := newHarness(t, google)
	harness.upstream.on("POST /auth/social/login", func(w http.ResponseWriter, _ *http.Request) {
		body := problem(409, "Identity.SocialEmailTaken", "trùng")
		body["details"] = []string{"link-token-moi"}
		writeJSON(w, 409, body)
	})
	recorder := harness.do(t, call{method: http.MethodGet, path: "/api/auth/oauth/google/callback?code=c&state=state-1",
		cookies: []*http.Cookie{harness.flowCookie(t, "google", "vi")}})
	link := cookieOf(recorder, api.LinkCookie)
	var stored struct{ Token, Provider string }
	if recorder.Header().Get("Location") != origin+"/login/link" || cookieOf(recorder, api.SessionCookie) != nil || link == nil ||
		!harness.sealer.Open(api.LinkCookie, link.Value, &stored) || stored.Token != "link-token-moi" || strings.Contains(link.Value, "link-token-moi") {
		t.Fatalf("Location %q, link %+v", recorder.Header().Get("Location"), stored)
	}
}

func TestProviderChuaBatLa404ProviderGiaChiKhiBatVaChiVeCallbackCuaShop(t *testing.T) {
	disabled := newHarness(t, api.OAuthConfig{})
	for _, path := range []string{"/api/auth/oauth/google", "/api/auth/oauth/twitter", "/api/auth/oauth/fake?redirect_uri=x"} {
		if recorder := disabled.do(t, call{method: http.MethodGet, path: path}); recorder.Code != 404 {
			t.Fatalf("%s: mã %d", path, recorder.Code)
		}
	}
	fake := newHarness(t, api.OAuthConfig{Fake: true})
	start := fake.do(t, call{method: http.MethodGet, path: "/api/auth/oauth/facebook"})
	if !strings.HasPrefix(start.Header().Get("Location"), origin+"/api/auth/oauth/fake?") {
		t.Fatalf("Location %q", start.Header().Get("Location"))
	}
	callback := url.QueryEscape(origin + "/api/auth/oauth/facebook/callback")
	if recorder := fake.do(t, call{method: http.MethodGet, path: "/api/auth/oauth/fake?redirect_uri=" + url.QueryEscape("https://evil.test/x")}); recorder.Code != 400 {
		t.Fatalf("redirect lạ: mã %d", recorder.Code)
	}
	form := fake.do(t, call{method: http.MethodGet, path: "/api/auth/oauth/fake?redirect_uri=" + callback + "&state=s&code_challenge=ch"})
	if form.Code != 200 || !strings.Contains(form.Body.String(), `name="email"`) {
		t.Fatalf("form: mã %d", form.Code)
	}
	back := fake.do(t, call{method: http.MethodGet, path: "/api/auth/oauth/fake?redirect_uri=" + callback + "&state=s&code_challenge=ch&email=" + url.QueryEscape(" A@B.vn ")})
	location, _ := url.Parse(back.Header().Get("Location"))
	code, _ := strings.CutPrefix(location.Query().Get("code"), "fake.")
	payload, _ := base64.RawURLEncoding.DecodeString(code)
	var claims map[string]any
	_ = json.Unmarshal(payload, &claims)
	if back.Code != 303 || location.Query().Get("state") != "s" || claims["Email"] != "a@b.vn" || claims["Subject"] != "fake-a@b.vn" || claims["Challenge"] != "ch" {
		t.Fatalf("mã %d, Location %q, claims %v", back.Code, location, claims)
	}
}

func TestUiLocaleChiTheoURLKhongTheoAcceptLanguage(t *testing.T) {
	harness := newHarness(t, google)
	type testCase struct {
		name, query, acceptLanguage, locale, title string
	}
	for _, testCase := range []testCase{
		{name: "gốc vi, trình duyệt tiếng Anh", acceptLanguage: "en-US,en;q=0.9", locale: "vi", title: "Chào mừng"},
		{name: "URL /en", query: "?locale=en", acceptLanguage: "vi", locale: "en", title: "Welcome"},
		{name: "URL locale chưa bật", query: "?locale=ja", locale: "vi", title: "Chào mừng"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			ui := decode[map[string]any](t, harness.do(t, call{method: http.MethodGet, path: "/api/ui" + testCase.query,
				header: map[string]string{"Accept-Language": testCase.acceptLanguage}}))
			messagesOf, _ := ui["messages"].(map[string]any)
			providers, _ := ui["socialProviders"].([]any)
			if ui["locale"] != testCase.locale || messagesOf["home.title"] != testCase.title || len(providers) != 1 || providers[0] != "google" {
				t.Fatalf("ui %v", ui)
			}
		})
	}
}

func TestTokenSapHetHanDuocLamMoiVaGhiCookieMoi(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("POST /auth/refresh", replyToken("moi", false))
	expiring := harness.sealed(t, api.SessionCookie, api.Session{AccessToken: "access-cu", AccessTokenExpiresAt: now.Add(10 * time.Second),
		RefreshToken: "refresh-cu", RefreshTokenExpiresAt: now.Add(time.Hour)})
	recorder := harness.do(t, call{method: http.MethodGet, path: "/api/session", cookies: []*http.Cookie{expiring}})
	var renewed api.Session
	if cookie := cookieOf(recorder, api.SessionCookie); cookie == nil || !harness.sealer.Open(api.SessionCookie, cookie.Value, &renewed) || renewed.AccessToken != "access-moi" {
		t.Fatalf("phiên mới %+v", renewed)
	}
}

func Test_ac250_1_storefront_lay_danh_muc_va_bo_suu_tap_theo_locale_cua_trang(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("GET /categories", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, []map[string]any{{"id": "019a0000-0000-7000-8000-000000000001", "locale": r.URL.Query().Get("locale"), "name": "Đồ chơi",
			"description": nil, "slug": "do-choi", "children": []map[string]any{{"id": "019a0000-0000-7000-8000-000000000002", "locale": "vi",
				"name": "Khủng long", "description": "Khớp nối", "slug": "khung-long", "children": []any{}}}}})
	})
	harness.upstream.on("GET /collections", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, []map[string]any{{"id": "019a0000-0000-7000-8000-000000000003", "locale": r.URL.Query().Get("locale"), "name": "Mùa đông",
			"description": nil, "slug": "mua-dong"}})
	})
	storefront := decode[map[string]any](t, harness.do(t, call{method: http.MethodGet, path: "/api/storefront?locale=en"}))
	categories, _ := storefront["categories"].([]any)
	collections, _ := storefront["collections"].([]any)
	if len(categories) != 1 || len(collections) != 1 {
		t.Fatalf("storefront %v", storefront)
	}
	category, _ := categories[0].(map[string]any)
	children, _ := category["children"].([]any)
	collection, _ := collections[0].(map[string]any)
	if category["locale"] != "en" || category["slug"] != "do-choi" || len(children) != 1 || collection["locale"] != "en" ||
		collection["id"] != "019a0000-0000-7000-8000-000000000003" {
		t.Fatalf("storefront %v", storefront)
	}
}

func TestStorefrontCatalogLoiTra500KhongLoChiTiet(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("GET /categories", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 500, problem(500, "boom", "")) })
	if recorder := harness.do(t, call{method: http.MethodGet, path: "/api/storefront"}); recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "catalog") {
		t.Fatalf("mã %d %s", recorder.Code, recorder.Body)
	}
}

func Test_ac250_1_search_gom_bien_the_theo_san_pham_kem_facet_va_chuyen_tham_so_toi_catalog(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	const (
		lamp     = "019a0000-0000-7000-8000-00000000000a"
		figure   = "019a0000-0000-7000-8000-00000000000b"
		category = "019a0000-0000-7000-8000-000000000001"
	)
	hit := func(product, slug, name string, price any) map[string]any {
		return map[string]any{"variantId": "019a0000-0000-7000-8000-0000000000ff", "productId": product, "sku": "S", "name": name, "slug": slug,
			"match": "text", "score": 0, "price": price}
	}
	harness.upstream.on("GET /search", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, []map[string]any{hit(lamp, "night-lamp", "Night lamp", 200000), hit(figure, "dino", "Dino", nil), hit(lamp, "night-lamp", "Night lamp", 150000)})
	})
	harness.upstream.on("GET /search/facets", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"categories": []map[string]any{{"categoryId": category, "count": 3}}, "attributes": []any{},
			"flags": map[string]any{"inStock": 1, "needsPrint": 2, "hasFile": 0}})
	})
	recorder := harness.do(t, call{method: http.MethodGet, path: "/api/search?locale=en&categoryId=" + category + "&minPrice=1000&inStock=true&sort=price_asc"})
	results := decode[map[string]any](t, recorder)
	products, _ := results["products"].([]any)
	if len(products) != 2 {
		t.Fatalf("sản phẩm %v", results)
	}
	first, _ := products[0].(map[string]any)
	second, _ := products[1].(map[string]any)
	if first["id"] != lamp || first["slug"] != "night-lamp" || first["price"] != float64(150000) || first["variantCount"] != float64(2) ||
		second["id"] != figure || second["price"] != nil || second["variantCount"] != float64(1) {
		t.Fatalf("gom theo sản phẩm %v", products)
	}
	facets, _ := results["facets"].(map[string]any)
	if facets["needsPrint"] != float64(2) || facets["inStock"] != float64(1) {
		t.Fatalf("facet %v", facets)
	}
	for _, path := range []string{"/search", "/search/facets"} {
		query, _ := url.ParseQuery(strings.SplitN(harness.upstream.lastURL(path), "?", 2)[1])
		if query.Get("locale") != "en" || query.Get("categoryId") != category || query.Get("minPrice") != "1000" || query.Get("inStock") != "true" ||
			query.Get("sort") != "price_asc" || query.Get("limit") != "50" {
			t.Fatalf("%s tham số %v", path, query)
		}
	}
}

func TestSearchCatalogTuChoiTra400(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("GET /search", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 400, problem(400, "validation_failed", "Thiếu điều kiện"))
	})
	harness.upstream.on("GET /search/facets", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 400, problem(400, "validation_failed", "")) })
	if recorder := harness.do(t, call{method: http.MethodGet, path: "/api/search"}); recorder.Code != http.StatusBadRequest {
		t.Fatalf("mã %d %s", recorder.Code, recorder.Body)
	}
}

func Test_ac250_1_slug_cu_tra_slug_hien_hanh_khong_co_thi_404(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("GET /slug-redirects/category/do-choi-cu", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"locale": r.URL.Query().Get("locale"), "slug": "do-choi"})
	})
	moved := decode[map[string]any](t, harness.do(t, call{method: http.MethodGet, path: "/api/slug-redirects/category/do-choi-cu?locale=en"}))
	if moved["locale"] != "en" || moved["slug"] != "do-choi" {
		t.Fatalf("slug cũ %v", moved)
	}
	if recorder := harness.do(t, call{method: http.MethodGet, path: "/api/slug-redirects/category/khong-co"}); recorder.Code != http.StatusNotFound {
		t.Fatalf("mã %d", recorder.Code)
	}
	if recorder := harness.do(t, call{method: http.MethodGet, path: "/api/slug-redirects/tag/x"}); recorder.Code != http.StatusBadRequest {
		t.Fatalf("loại sai: %d", recorder.Code)
	}
}

func Test_ac250_1_slug_cong_khai_moi_locale_cho_sitemap(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	const productID = "0190f5a0-0000-7000-8000-000000000001"
	harness.upstream.on("GET /slugs/product", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, []map[string]any{{"id": productID, "locale": "en", "slug": "night-lamp"}, {"id": productID, "locale": "vi", "slug": "den-ngu"}})
	})
	slugs := decode[[]map[string]any](t, harness.do(t, call{method: http.MethodGet, path: "/api/slugs/product"}))
	if len(slugs) != 2 || slugs[0]["id"] != productID || slugs[0]["locale"] != "en" || slugs[1]["slug"] != "den-ngu" {
		t.Fatalf("slug công khai %v", slugs)
	}
	if recorder := harness.do(t, call{method: http.MethodGet, path: "/api/slugs/tag"}); recorder.Code != http.StatusBadRequest {
		t.Fatalf("loại sai: %d", recorder.Code)
	}
}

func Test_ac250_2_trang_san_pham_gom_chi_tiet_bien_the_nhan_cung_cap_anh_va_canh_bao(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	const (
		product  = "019a0000-0000-7000-8000-00000000000a"
		usb      = "019a0000-0000-7000-8000-0000000000a1"
		battery  = "019a0000-0000-7000-8000-0000000000a2"
		general  = "019a0000-0000-7000-8000-0000000000b1"
		ofUSB    = "019a0000-0000-7000-8000-0000000000b2"
		notReady = "019a0000-0000-7000-8000-0000000000b3"
	)
	harness.upstream.on("GET /products/night-lamp", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"id": product, "locale": r.URL.Query().Get("locale"), "name": "Night lamp", "description": "<b>Ấm</b>",
			"slug": "night-lamp", "seoTitle": nil, "seoDescription": nil, "categoryId": "019a0000-0000-7000-8000-000000000001", "taxonIds": []any{},
			"attributes": []any{}, "alternates": []map[string]any{{"locale": "vi", "slug": "den-ngu"}},
			"specs":   []map[string]any{{"code": "wattage", "label": "Wattage", "dataType": "number", "unit": "W", "values": []string{"5.5"}}},
			"options": []map[string]any{{"code": "power-source", "label": "Power", "values": []map[string]any{{"code": "usb", "label": "USB"}, {"code": "battery", "label": "Battery"}}}},
			"variants": []map[string]any{
				{"id": usb, "sku": "L-USB", "options": []map[string]any{{"code": "power-source", "value": "usb"}}, "price": 150000, "hasFile": true},
				{"id": battery, "sku": "L-BAT", "options": []map[string]any{{"code": "power-source", "value": "battery"}}, "price": nil, "hasFile": false}},
			"media": []map[string]any{{"mediaId": general, "variantId": nil, "alt": "Đèn"}, {"mediaId": ofUSB, "variantId": usb, "alt": nil},
				{"mediaId": notReady, "variantId": nil, "alt": "x"}}})
	})
	harness.upstream.on("GET /products/"+product+"/safety", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"warning": "Không cho trẻ dưới 3 tuổi", "usage": nil, "claims": []map[string]any{{"kind": "ce", "statement": "Đạt CE"}}})
	})
	supply := func(label string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, 200, map[string]any{"supplyMethod": "x", "available": 0, "fromStock": 0, "toMake": 0, "unavailable": 0, "labels": []string{label}})
		}
	}
	harness.upstream.on("GET /variants/"+usb+"/supply", supply("in_stock"))
	harness.upstream.on("GET /variants/"+battery+"/supply", supply("made_to_order"))
	harness.upstream.on("GET /media", func(w http.ResponseWriter, _ *http.Request) {
		rendition := func(width int, hash string) map[string]any {
			return map[string]any{"width": width, "height": width, "format": "webp", "path": "/media/" + hash + ".webp", "size": 10}
		}
		writeJSON(w, 200, []map[string]any{
			{"id": ofUSB, "width": 800, "height": 800, "renditions": []any{rendition(480, "b"), rendition(800, "c")}},
			{"id": general, "width": 1200, "height": 900, "renditions": []any{rendition(1200, "a")}}})
	})
	page := decode[map[string]any](t, harness.do(t, call{method: http.MethodGet, path: "/api/products/night-lamp?locale=en"}))
	if page["locale"] != "en" || page["name"] != "Night lamp" || page["description"] != "<b>Ấm</b>" || page["slug"] != "night-lamp" {
		t.Fatalf("chi tiết %v", page)
	}
	images, _ := json.Marshal(page["images"])
	if string(images) != `[{"alt":"Đèn","height":900,"renditions":[{"format":"webp","path":"/media/a.webp","width":1200}],"variantId":null,"width":1200},`+
		`{"alt":null,"height":800,"renditions":[{"format":"webp","path":"/media/b.webp","width":480},{"format":"webp","path":"/media/c.webp","width":800}],"variantId":"`+usb+`","width":800}]` {
		t.Fatalf("ảnh (theo thứ tự bộ ảnh, bỏ ảnh chưa xử lý xong): %s", images)
	}
	variants, _ := json.Marshal(page["variants"])
	if string(variants) != `[{"hasFile":true,"id":"`+usb+`","labels":["in_stock"],"options":{"power-source":"usb"},"price":150000,"sku":"L-USB"},`+
		`{"hasFile":false,"id":"`+battery+`","labels":["made_to_order"],"options":{"power-source":"battery"},"price":null,"sku":"L-BAT"}]` {
		t.Fatalf("biến thể %s", variants)
	}
	if specs, _ := json.Marshal(page["specs"]); string(specs) != `[{"dataType":"number","label":"Wattage","unit":"W","values":["5.5"]}]` {
		t.Fatalf("thông số %s", specs)
	}
	safety, _ := json.Marshal(page["safety"])
	options, _ := json.Marshal(page["options"])
	if string(safety) != `{"claims":[{"kind":"ce","statement":"Đạt CE"}],"usage":null,"warning":"Không cho trẻ dưới 3 tuổi"}` ||
		string(options) != `[{"code":"power-source","label":"Power","values":[{"code":"usb","label":"USB"},{"code":"battery","label":"Battery"}]}]` {
		t.Fatalf("an toàn %s, thuộc tính %s", safety, options)
	}
	if query := harness.upstream.last("/media").query; query != "ids="+general+"&ids="+ofUSB+"&ids="+notReady {
		t.Fatalf("hỏi ảnh %s", query)
	}
	if recorder := harness.do(t, call{method: http.MethodGet, path: "/api/products/khong-co"}); recorder.Code != http.StatusNotFound {
		t.Fatalf("không có sản phẩm: %d", recorder.Code)
	}
}

func Test_ac250_2_tien_te_kem_ty_gia_tu_localization(t *testing.T) {
	harness := newHarness(t, api.OAuthConfig{})
	harness.upstream.on("GET /currencies", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, []map[string]any{{"code": "VND", "name": "Đồng", "symbol": "₫", "minorUnit": 0, "vndPerUnit": 1, "rateEffectiveAt": nil},
			{"code": "USD", "name": "Dollar", "symbol": "$", "minorUnit": 2, "vndPerUnit": 25400.5, "rateEffectiveAt": "2026-12-01T00:00:00Z"}})
	})
	currencies, _ := json.Marshal(decode[[]map[string]any](t, harness.do(t, call{method: http.MethodGet, path: "/api/currencies"})))
	if string(currencies) != `[{"code":"VND","minorUnit":0,"name":"Đồng","symbol":"₫","vndPerUnit":1},{"code":"USD","minorUnit":2,"name":"Dollar","symbol":"$","vndPerUnit":25400.5}]` {
		t.Fatalf("tiền tệ %s", currencies)
	}
}
