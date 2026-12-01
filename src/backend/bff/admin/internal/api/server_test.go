package api_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"minibox/bff/admin/internal/api"
	"minibox/bff/admin/internal/clients/identity"
	"minibox/bff/admin/internal/clients/localization"
	"minibox/bff/admin/internal/integrations/messages"
)

const origin = "https://admin.minibox.test"

var now = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

// upstream giả lập identity và localization (chung một server, path khác nhau); handler đặt theo test.
type upstream struct {
	t         *testing.T
	mutex     sync.Mutex
	handlers  map[string]http.HandlerFunc
	requests  []*http.Request
	refreshes atomic.Int32
}

func (fake *upstream) on(pattern string, handler http.HandlerFunc) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.handlers[pattern] = handler
}

func (fake *upstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	recorded := r.Clone(r.Context())
	recorded.Body = io.NopCloser(bytes.NewReader(body))
	fake.mutex.Lock()
	handler, ok := fake.handlers[r.Method+" "+r.URL.Path]
	fake.requests = append(fake.requests, recorded)
	fake.mutex.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"type": "x", "title": "x", "status": 404, "code": "not_found"})
		return
	}
	handler(w, r)
}

func (fake *upstream) last(path string) *http.Request {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	for i := len(fake.requests) - 1; i >= 0; i-- {
		if fake.requests[i].URL.Path == path {
			return fake.requests[i]
		}
	}
	return nil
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

func accessToken(perms any) string {
	payload, _ := json.Marshal(map[string]any{"sub": "staff", "perms": perms})
	return "header." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func token(name string, accessExpiresIn time.Duration, methods ...string) map[string]any {
	return map[string]any{
		"accessToken": accessToken(map[string][]string{"*": {"localization.message.manage"}}) + name, "accessTokenExpiresAt": now.Add(accessExpiresIn),
		"refreshToken": "refresh-" + name, "refreshTokenExpiresAt": now.Add(8 * time.Hour), "authMethods": methods, "mfaRequired": false,
	}
}

type harness struct {
	upstream *upstream
	handler  http.Handler
	sealer   *api.SessionSealer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	fake := &upstream{t: t, handlers: map[string]http.HandlerFunc{}}
	fake.on("GET /locales", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, []map[string]any{{"code": "vi", "name": "Tiếng Việt", "fallbackCode": nil}, {"code": "en", "name": "English", "fallbackCode": "vi"}})
	})
	fake.on("GET /messages/en/admin", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"locale": "en", "namespace": "admin", "messages": map[string]string{
			"error.Identity.InvalidCredentials": "Wrong username or password.", "dashboard.title": "Overview"}})
	})
	fake.on("GET /messages/vi/admin", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"locale": "vi", "namespace": "admin", "messages": map[string]string{"dashboard.title": "Tổng quan"}})
	})
	fake.on("POST /auth/refresh", func(w http.ResponseWriter, _ *http.Request) {
		fake.refreshes.Add(1)
		time.Sleep(20 * time.Millisecond) // mô phỏng cửa sổ để các request đồng thời chồng lên nhau
		writeJSON(w, 200, token("refreshed", 5*time.Minute, "pwd", "mfa"))
	})
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	identityClient, err := identity.NewClientWithResponses(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	localizationClient, err := localization.NewClientWithResponses(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := api.NewSessionSealer(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return now }
	handler, err := api.NewServer(api.Config{Identity: identityClient, Localization: localizationClient,
		Messages: messages.NewCache(localizationClient, time.Minute, clock), Sealer: sealer, Origin: origin, Now: clock}).Handler()
	if err != nil {
		t.Fatal(err)
	}
	return &harness{upstream: fake, handler: handler, sealer: sealer}
}

type call struct {
	method, path, body string
	session            *api.Session
	headers            map[string]string
}

func (harness *harness) do(t *testing.T, request call) *httptest.ResponseRecorder {
	t.Helper()
	httpRequest := httptest.NewRequest(request.method, request.path, strings.NewReader(request.body))
	if request.body != "" {
		httpRequest.Header.Set("Content-Type", "application/json")
	}
	if request.method != http.MethodGet {
		httpRequest.Header.Set("Origin", origin)
	}
	for name, value := range request.headers {
		httpRequest.Header.Set(name, value)
	}
	if request.session != nil {
		value, err := harness.sealer.Seal(*request.session)
		if err != nil {
			t.Fatal(err)
		}
		httpRequest.AddCookie(&http.Cookie{Name: api.SessionCookie, Value: value})
	}
	recorder := httptest.NewRecorder()
	harness.handler.ServeHTTP(recorder, httpRequest)
	return recorder
}

func sessionCookie(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == api.SessionCookie {
			return cookie
		}
	}
	return nil
}

func freshSession(methods ...string) *api.Session {
	return &api.Session{AccessToken: accessToken(map[string][]string{"*": {"localization.message.manage"}, "wh:2": {"inventory.read"}}),
		AccessTokenExpiresAt: now.Add(4 * time.Minute), RefreshToken: "refresh-current", RefreshTokenExpiresAt: now.Add(8 * time.Hour),
		AuthMethods: methods}
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatalf("thân response %q: %v", recorder.Body.String(), err)
	}
	return value
}

func Test_ac208_1_ac212_4_dang_nhap_dat_cookie_phien_khong_tra_token(t *testing.T) {
	harness := newHarness(t)
	harness.upstream.on("POST /auth/login", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, token("login", 5*time.Minute, "pwd"))
	})
	response := harness.do(t, call{method: "POST", path: "/api/auth/login", body: `{"identifier":"staff","password":"secret-password"}`,
		headers: map[string]string{"X-Forwarded-For": "6.6.6.6, 203.0.113.9"}})
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("mong 204 không thân, có %d %s", response.Code, response.Body)
	}
	cookie := sessionCookie(t, response)
	if cookie == nil || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Fatalf("cookie phiên sai thuộc tính: %+v", cookie)
	}
	session := harness.sealer.Unseal(cookie.Value, now)
	if session == nil || session.RefreshToken != "refresh-login" {
		t.Fatalf("cookie không chứa phiên identity trả về: %+v", session)
	}
	var body identity.LoginRequest
	_ = json.NewDecoder(harness.upstream.last("/auth/login").Body).Decode(&body)
	if body.Ip != "203.0.113.9" {
		t.Fatalf("IP gửi identity phải là phần tử cuối X-Forwarded-For, có %q", body.Ip)
	}
}

func TestLoiDichTheoLocaleCuaRequest(t *testing.T) {
	harness := newHarness(t)
	harness.upstream.on("POST /auth/login", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 422, problem(422, "Identity.InvalidCredentials", "Email/tên đăng nhập hoặc mật khẩu không đúng."))
	})
	for _, testCase := range []struct {
		name, acceptLanguage, localeCookie, detail string
	}{
		{"accept-language en-US khớp en", "en-US,en;q=0.9", "", "Wrong username or password."},
		{"cookie vi thắng accept-language", "en", "vi", "Email/tên đăng nhập hoặc mật khẩu không đúng."},
		{"locale không bật rơi về vi", "ja", "", "Email/tên đăng nhập hoặc mật khẩu không đúng."},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			headers := map[string]string{"Accept-Language": testCase.acceptLanguage}
			if testCase.localeCookie != "" {
				headers["Cookie"] = api.LocaleCookie + "=" + testCase.localeCookie
			}
			response := harness.do(t, call{method: "POST", path: "/api/auth/login", body: `{"identifier":"a","password":"b"}`, headers: headers})
			got := decode[map[string]any](t, response)
			if response.Code != 422 || got["code"] != "Identity.InvalidCredentials" || got["detail"] != testCase.detail {
				t.Fatalf("có %d %v", response.Code, got)
			}
		})
	}
}

func TestRequestGhiSaiOriginBiChan(t *testing.T) {
	harness := newHarness(t)
	for _, testCase := range []struct{ name, origin string }{{"thiếu Origin", ""}, {"origin khác", "https://evil.test"}} {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/api/auth/logout", nil)
			if testCase.origin != "" {
				request.Header.Set("Origin", testCase.origin)
			}
			recorder := httptest.NewRecorder()
			harness.handler.ServeHTTP(recorder, request)
			if got := decode[map[string]any](t, recorder); recorder.Code != 403 || got["code"] != "bad_origin" {
				t.Fatalf("có %d %v", recorder.Code, got)
			}
		})
	}
}

func TestPhienTraQuyenTheoPhamViVaChuaDangNhapLa401(t *testing.T) {
	harness := newHarness(t)
	response := harness.do(t, call{method: "GET", path: "/api/session", session: freshSession("pwd", "mfa")})
	got := decode[struct {
		AuthMethods []string            `json:"authMethods"`
		Permissions map[string][]string `json:"permissions"`
	}](t, response)
	if response.Code != 200 || len(got.AuthMethods) != 2 || got.Permissions["wh:2"][0] != "inventory.read" {
		t.Fatalf("có %d %+v", response.Code, got)
	}
	if strings.Contains(response.Body.String(), "refresh-current") {
		t.Fatal("token lộ ra thân response")
	}
	anonymous := harness.do(t, call{method: "GET", path: "/api/session"})
	if got := decode[map[string]any](t, anonymous); anonymous.Code != 401 || got["code"] != "unauthenticated" {
		t.Fatalf("có %d %v", anonymous.Code, got)
	}
}

func TestLamMoiTokenGomRequestDongThoiVaGhiCookieMoi(t *testing.T) {
	harness := newHarness(t)
	expiring := freshSession("pwd", "mfa")
	expiring.AccessTokenExpiresAt = now.Add(10 * time.Second)
	var wait sync.WaitGroup
	responses := make([]*httptest.ResponseRecorder, 5)
	for i := range responses {
		wait.Go(func() { responses[i] = harness.do(t, call{method: "GET", path: "/api/session", session: expiring}) })
	}
	wait.Wait()
	if count := harness.upstream.refreshes.Load(); count != 1 {
		t.Fatalf("mong một lần gọi /auth/refresh, có %d", count)
	}
	for _, response := range responses {
		cookie := sessionCookie(t, response)
		if response.Code != 200 || cookie == nil || harness.sealer.Unseal(cookie.Value, now).RefreshToken != "refresh-refreshed" {
			t.Fatalf("response thiếu cookie phiên mới: %d %v", response.Code, cookie)
		}
	}
}

func TestLamMoiBiTuChoiThiXoaPhienIdentityTamLoiThiGiuPhien(t *testing.T) {
	for _, testCase := range []struct {
		name         string
		status       int
		wantCode     int
		wantClearing bool
	}{
		{"refresh token bị thu hồi", 401, 401, true},
		{"identity tạm lỗi", 503, 200, false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			harness := newHarness(t)
			harness.upstream.on("POST /auth/refresh", func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, testCase.status, problem(testCase.status, "Identity.InvalidRefreshToken", "x"))
			})
			expiring := freshSession("pwd", "mfa")
			expiring.RefreshToken = "refresh-" + testCase.name
			expiring.AccessTokenExpiresAt = now.Add(time.Second)
			response := harness.do(t, call{method: "GET", path: "/api/session", session: expiring})
			cookie := sessionCookie(t, response)
			if response.Code != testCase.wantCode || (cookie != nil && cookie.MaxAge < 0) != testCase.wantClearing {
				t.Fatalf("có %d, cookie %+v", response.Code, cookie)
			}
		})
	}
}

func Test_ac208_2_step_up_giu_phien_con_401_khac_xoa_phien(t *testing.T) {
	for _, testCase := range []struct {
		code         string
		wantClearing bool
	}{{"step_up_required", false}, {"Identity.Unauthenticated", true}} {
		t.Run(testCase.code, func(t *testing.T) {
			harness := newHarness(t)
			harness.upstream.on("POST /auth/mfa/enrollment", func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, 401, problem(401, testCase.code, "Cần xác thực lại."))
			})
			response := harness.do(t, call{method: "POST", path: "/api/auth/mfa/enroll", session: freshSession("pwd", "mfa")})
			cookie := sessionCookie(t, response)
			if got := decode[map[string]any](t, response); response.Code != 401 || got["code"] != testCase.code {
				t.Fatalf("có %d %v", response.Code, got)
			}
			if (cookie != nil && cookie.MaxAge < 0) != testCase.wantClearing {
				t.Fatalf("xoá cookie = %v, cookie %+v", testCase.wantClearing, cookie)
			}
		})
	}
}

func TestXacMinhMFAThayPhienVaGuiTokenCu(t *testing.T) {
	harness := newHarness(t)
	harness.upstream.on("POST /auth/mfa/verify", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, token("mfa", 5*time.Minute, "pwd", "mfa"))
	})
	response := harness.do(t, call{method: "POST", path: "/api/auth/mfa", body: `{"code":"123456"}`, session: freshSession("pwd")})
	cookie := sessionCookie(t, response)
	if response.Code != 204 || cookie == nil || !slicesContains(harness.sealer.Unseal(cookie.Value, now).AuthMethods, "mfa") {
		t.Fatalf("có %d %v", response.Code, cookie)
	}
	upstreamRequest := harness.upstream.last("/auth/mfa/verify")
	var body identity.MfaVerifyRequest
	_ = json.NewDecoder(upstreamRequest.Body).Decode(&body)
	if !strings.HasPrefix(upstreamRequest.Header.Get("Authorization"), "Bearer header.") || body.RefreshToken == nil || *body.RefreshToken != "refresh-current" {
		t.Fatalf("identity phải nhận access token và refresh token cũ: %v %+v", upstreamRequest.Header, body)
	}
}

func slicesContains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func TestDangXuatLuonXoaCookieDuIdentityLoi(t *testing.T) {
	harness := newHarness(t)
	harness.upstream.on("POST /auth/logout", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 500, problem(500, "internal", "")) })
	response := harness.do(t, call{method: "POST", path: "/api/auth/logout", session: freshSession("pwd", "mfa")})
	if cookie := sessionCookie(t, response); response.Code != 204 || cookie == nil || cookie.MaxAge >= 0 {
		t.Fatalf("có %d %+v", response.Code, cookie)
	}
}

func TestXuatBanChuyenTiepIdempotencyKeyVaBoCacheChuoi(t *testing.T) {
	harness := newHarness(t)
	var loads atomic.Int32
	harness.upstream.on("GET /messages/vi/admin", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"locale": "vi", "namespace": "admin", "messages": map[string]string{"k": fmt.Sprint(loads.Add(1))}})
	})
	harness.upstream.on("POST /admin/messages/admin/vi/publish", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"published": 3})
	})
	ui := func() string {
		return decode[map[string]any](t, harness.do(t, call{method: "GET", path: "/api/ui"}))["messages"].(map[string]any)["k"].(string)
	}
	first := ui()
	if ui() != first {
		t.Fatal("trong TTL phải dùng cache")
	}
	response := harness.do(t, call{method: "POST", path: "/api/settings/translations/admin/vi/publish", session: freshSession("pwd", "mfa"),
		headers: map[string]string{"Idempotency-Key": "browser-key"}})
	if got := decode[map[string]any](t, response); response.Code != 200 || got["published"] != float64(3) {
		t.Fatalf("có %d %v", response.Code, got)
	}
	if key := harness.upstream.last("/admin/messages/admin/vi/publish").Header.Get("Idempotency-Key"); key != "browser-key" {
		t.Fatalf("Idempotency-Key phải chuyển tiếp, có %q", key)
	}
	if ui() == first {
		t.Fatal("xuất bản xong phải nạp lại chuỗi")
	}
}

func TestGhiKhongCoIdempotencyKeyThiBFFSinh(t *testing.T) {
	harness := newHarness(t)
	harness.upstream.on("PUT /admin/locales/en", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	response := harness.do(t, call{method: "PUT", path: "/api/settings/languages/en", session: freshSession("pwd", "mfa"),
		body: `{"name":"English","enabled":true,"sortOrder":2,"fallbackCode":null,"version":1}`})
	if response.Code != 204 || harness.upstream.last("/admin/locales/en").Header.Get("Idempotency-Key") == "" {
		t.Fatalf("có %d, thiếu Idempotency-Key gửi service", response.Code)
	}
}

func TestBanDichKhongCoQuyenNgonNguThiDungLocaleDangBat(t *testing.T) {
	harness := newHarness(t)
	harness.upstream.on("GET /admin/locales", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 403, problem(403, "forbidden", "")) })
	harness.upstream.on("GET /admin/messages", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, []any{}) })
	response := harness.do(t, call{method: "GET", path: "/api/settings/translations?namespace=admin", session: freshSession("pwd", "mfa")})
	got := decode[struct {
		Locales []struct{ Code string } `json:"locales"`
	}](t, response)
	if response.Code != 200 || len(got.Locales) != 2 || got.Locales[1].Code != "en" {
		t.Fatalf("có %d %+v", response.Code, got)
	}
	languages := harness.do(t, call{method: "GET", path: "/api/settings/languages", session: freshSession("pwd", "mfa")})
	if languages.Code != 403 {
		t.Fatalf("màn ngôn ngữ thiếu quyền phải 403, có %d", languages.Code)
	}
}

func TestRequestLechHopDongTra400(t *testing.T) {
	harness := newHarness(t)
	response := harness.do(t, call{method: "GET", path: "/api/settings/translations?namespace=other", session: freshSession("pwd", "mfa")})
	if got := decode[map[string]any](t, response); response.Code != 400 || got["code"] != "request.invalid" || got["details"] != nil {
		t.Fatalf("có %d %v", response.Code, got)
	}
}

func TestCookieBiSuaHoacHetHanThiBo(t *testing.T) {
	harness := newHarness(t)
	value, _ := harness.sealer.Seal(*freshSession("pwd"))
	tampered := value[:len(value)-2] + "AA"
	expired := freshSession("pwd")
	expired.RefreshTokenExpiresAt = now.Add(-time.Second)
	expiredValue, _ := harness.sealer.Seal(*expired)
	for name, cookie := range map[string]string{"bị sửa": tampered, "hết hạn": expiredValue} {
		t.Run(name, func(t *testing.T) {
			if harness.sealer.Unseal(cookie, now) != nil {
				t.Fatal("phải bỏ cookie")
			}
		})
	}
}

func Test_ac208_1_dang_ky_MFA_chuyen_secret_va_ma_khoi_phuc_bang_access_token_cua_phien(t *testing.T) {
	harness := newHarness(t)
	harness.upstream.on("POST /auth/mfa/enrollment", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"secret": "JBSWY3DP", "otpauthUri": "otpauth://totp/Minibox:staff?secret=JBSWY3DP"})
	})
	harness.upstream.on("POST /auth/mfa/enrollment/confirm", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, []string{"code-1", "code-2"})
	})
	enroll := harness.do(t, call{method: "POST", path: "/api/auth/mfa/enroll", session: freshSession("pwd")})
	if got := decode[map[string]string](t, enroll); enroll.Code != 200 || got["secret"] != "JBSWY3DP" || got["otpauthUri"] == "" {
		t.Fatalf("có %d %v", enroll.Code, got)
	}
	confirm := harness.do(t, call{method: "POST", path: "/api/auth/mfa/enroll/confirm", body: `{"code":"123456"}`, session: freshSession("pwd")})
	got := decode[struct {
		RecoveryCodes []string `json:"recoveryCodes"`
	}](t, confirm)
	if confirm.Code != 200 || len(got.RecoveryCodes) != 2 {
		t.Fatalf("có %d %+v", confirm.Code, got)
	}
	if authorization := harness.upstream.last("/auth/mfa/enrollment/confirm").Header.Get("Authorization"); !strings.HasPrefix(authorization, "Bearer ") {
		t.Fatalf("identity phải nhận access token của phiên, có %q", authorization)
	}
	if strings.Contains(enroll.Body.String()+confirm.Body.String(), "refresh-current") {
		t.Fatal("token lộ ra thân response")
	}
}
