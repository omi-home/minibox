package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
	"minibox/services/identity/internal/integrations/social"
)

const (
	verifier    = "verifier-0123456789-0123456789-0123456789-abc"
	redirectURI = "https://shop.minibox.test/api/auth/oauth/google/callback"
)

// fakeCode dựng code giả của provider fake với PKCE verifier mặc định.
func fakeCode(subject, emailAddress string, emailVerified bool) string {
	return social.FakeCode(subject, emailAddress, verifier, emailVerified)
}

// socialLogin gửi POST /auth/social/login với verifier mặc định.
func (harness *harness) socialLogin(provider, code string) (int, []byte) {
	harness.t.Helper()
	return harness.post("/auth/social/login", map[string]string{"provider": provider, "code": code, "codeVerifier": verifier, "redirectUri": redirectURI}, "")
}

// linkToken đăng nhập Google với email đã có tài khoản, đòi 409 Identity.SocialEmailTaken và trả link token ở details[0].
func (harness *harness) linkToken(subject, emailAddress string) string {
	harness.t.Helper()
	status, content := harness.socialLogin("google", fakeCode(subject, emailAddress, true))
	result := decode[problem](harness.t, content)
	if status != http.StatusConflict || result.Code != "Identity.SocialEmailTaken" || len(result.Details) != 1 {
		harness.t.Fatalf("%d %s", status, content)
	}
	return result.Details[0]
}

func Test_ac248_1_first_social_login_with_new_email_creates_account(t *testing.T) {
	harness := newHarness(t)
	tokens := decode[tokenResponse](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/social/login",
		map[string]string{"provider": "google", "code": fakeCode("g-123", "Lan@Gmail.com", true), "codeVerifier": verifier, "redirectUri": redirectURI}, ""))
	if !slices.Equal(tokens.AuthMethods, []string{"google"}) || tokens.MfaRequired {
		t.Fatalf("%+v", tokens)
	}
	if got := scalar[string](harness, "SELECT a.kind || '|' || CASE WHEN a.email_verified_at IS NULL THEN 'unverified' ELSE 'verified' END"+
		" || '|' || CASE WHEN a.password_hash IS NULL THEN 'nopwd' ELSE 'pwd' END || '|' || l.provider || ':' || l.subject"+
		" FROM account a JOIN external_login l ON l.account_id = a.id WHERE a.email = 'lan@gmail.com'"); got != "customer|verified|nopwd|google:g-123" {
		t.Fatal(got)
	}
	if status, _ := harness.socialLogin("google", fakeCode("g-123", "lan@gmail.com", true)); status != http.StatusOK || scalar[int64](harness, "SELECT count(*) FROM account") != 1 {
		t.Fatal("lần sau vào lại đúng tài khoản, không tạo thêm")
	}
	harness.expect(http.StatusOK, http.MethodPost, "/auth/social/login",
		map[string]string{"provider": "facebook", "code": fakeCode("fb-9", "minh@example.vn", true), "codeVerifier": verifier, "redirectUri": redirectURI}, "")
	if scalar[int64](harness, "SELECT count(*) FROM external_login WHERE provider = 'facebook' AND subject = 'fb-9'") != 1 {
		t.Fatal("facebook")
	}
}

func TestLienKetXaHoi(t *testing.T) {
	harness := newHarness(t)

	t.Run("ac248_2 email provider trùng tài khoản có sẵn: 409 kèm link token, không tạo tài khoản, không tự liên kết", func(t *testing.T) {
		harness.addAccount(domain.KindCustomer, "an@minibox.vn", "", true, true)
		token := harness.linkToken("g-an", "AN@minibox.vn")
		if len(token) < 43 || scalar[int64](harness, "SELECT count(*) FROM external_login") != 0 || scalar[int64](harness, "SELECT count(*) FROM account") != 1 {
			t.Fatal("không được tạo/liên kết")
		}
		harness.linkToken("g-an", "an@minibox.vn")
		token = harness.linkToken("g-an", "an@minibox.vn")
		if status, _ := harness.post("/auth/social/link/verify", map[string]string{"linkToken": token, "code": "000000"}, ""); status != http.StatusBadRequest {
			t.Fatal(status)
		}
	})

	t.Run("ac248_3 xác minh bằng mã gửi email tài khoản cũ: liên kết, mở phiên tài khoản cũ; token đã dùng hết hiệu lực", func(t *testing.T) {
		id := scalar[string](harness, "SELECT id::text FROM account WHERE email = 'an@minibox.vn'")
		token := harness.linkToken("g-an", "an@minibox.vn")
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/social/link/code", map[string]string{"linkToken": token}, "")
		code := harness.lastMatch("an@minibox.vn", sixDigitPattern)
		tokens := decode[tokenResponse](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/social/link/verify",
			map[string]string{"linkToken": token, "code": code}, ""))
		if !slices.Equal(tokens.AuthMethods, []string{"google"}) {
			t.Fatal(tokens.AuthMethods)
		}
		if got := scalar[string](harness, "SELECT a.id || '|' || CASE WHEN a.password_hash IS NULL THEN 'nopwd' ELSE 'pwd' END || '|' || l.provider || ':' || l.subject"+
			" FROM account a JOIN external_login l ON l.account_id = a.id"); got != id+"|pwd|google:g-an" {
			t.Fatal(got)
		}
		if scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'ExternalLoginLinked'") != 1 {
			t.Fatal("audit")
		}
		if status, _ := harness.socialLogin("google", fakeCode("g-an", "an@minibox.vn", true)); status != http.StatusOK {
			t.Fatal("lần sau vào thẳng tài khoản cũ")
		}
		if status, _ := harness.post("/auth/social/link/verify", map[string]string{"linkToken": token, "code": code}, ""); status != http.StatusBadRequest {
			t.Fatal("token đã dùng phải hết hiệu lực")
		}
	})

	t.Run("ac248_3 liên kết bằng cách đăng nhập tài khoản cũ: phiên mới của đúng tài khoản; tài khoản khác, phiên cũ, chưa đăng nhập bị từ chối", func(t *testing.T) {
		id := harness.addAccount(domain.KindCustomer, "binh@minibox.vn", "", true, true)
		other := harness.addAccount(domain.KindCustomer, "cuong@minibox.vn", "", true, true)
		token := harness.linkToken("g-binh", "binh@minibox.vn")
		link := func(bearer string) int {
			status, _ := harness.post("/auth/social/link", map[string]string{"linkToken": token}, bearer)
			return status
		}
		if link(harness.token(other, domain.KindCustomer, nil, 0, "pwd")) != http.StatusBadRequest ||
			link(harness.token(id, domain.KindCustomer, nil, 10*time.Minute, "pwd")) != http.StatusUnauthorized || link("") != http.StatusUnauthorized {
			t.Fatal("phải từ chối")
		}
		if link(harness.token(id, domain.KindCustomer, nil, 0, "pwd")) != http.StatusNoContent ||
			scalar[string](harness, "SELECT account_id::text FROM external_login WHERE subject = 'g-binh'") != id {
			t.Fatal("phiên mới của đúng tài khoản phải liên kết được")
		}
	})

	t.Run("ac248_3 chống chiếm trước: tài khoản chưa xác minh không liên kết qua đăng nhập; qua mã email thì xác minh, xoá mật khẩu đặt trước, thu hồi mọi phiên", func(t *testing.T) {
		id := harness.addAccount(domain.KindCustomer, "nan-nhan@gmail.com", "", true, false)
		attacker := harness.mustLogin("nan-nhan@gmail.com")
		token := harness.linkToken("g-victim", "nan-nhan@gmail.com")
		if status, _ := harness.post("/auth/social/link", map[string]string{"linkToken": token}, harness.token(id, domain.KindCustomer, nil, 0, "pwd")); status != http.StatusBadRequest {
			t.Fatal("mật khẩu của tài khoản chưa xác minh không chứng minh sở hữu email")
		}
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/social/link/code", map[string]string{"linkToken": token}, "")
		harness.expect(http.StatusOK, http.MethodPost, "/auth/social/link/verify",
			map[string]string{"linkToken": token, "code": harness.lastMatch("nan-nhan@gmail.com", sixDigitPattern)}, "")
		if got := scalar[string](harness, "SELECT CASE WHEN a.email_verified_at IS NULL THEN 'unverified' ELSE 'verified' END || '|' || CASE WHEN a.password_hash IS NULL THEN 'nopwd' ELSE 'pwd' END"+
			" || '|' || l.provider FROM account a JOIN external_login l ON l.account_id = a.id WHERE a.id = '"+id+"'"); got != "verified|nopwd|google" {
			t.Fatal(got)
		}
		if status, _ := harness.refresh(attacker.RefreshToken); status != http.StatusUnauthorized {
			t.Fatal("phiên của kẻ đăng ký trước phải bị thu hồi")
		}
	})

	t.Run("ac248_3 mã email sai 5 lần thì huỷ yêu cầu; gửi mã quá 5 lần mỗi yêu cầu bị từ chối", func(t *testing.T) {
		harness.addAccount(domain.KindCustomer, "dung@minibox.vn", "", true, true)
		token := harness.linkToken("g-dung", "dung@minibox.vn")
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/social/link/code", map[string]string{"linkToken": token}, "")
		code := harness.lastMatch("dung@minibox.vn", sixDigitPattern)
		wrong := "000000"
		if code == wrong {
			wrong = "111111"
		}
		for range domain.MaxFailedAttempts {
			harness.expect(http.StatusBadRequest, http.MethodPost, "/auth/social/link/verify", map[string]string{"linkToken": token, "code": wrong}, "")
		}
		harness.expect(http.StatusBadRequest, http.MethodPost, "/auth/social/link/verify", map[string]string{"linkToken": token, "code": code}, "")
		again := harness.linkToken("g-dung", "dung@minibox.vn")
		for range domain.MaxLinkCodesSent {
			harness.expect(http.StatusNoContent, http.MethodPost, "/auth/social/link/code", map[string]string{"linkToken": again}, "")
		}
		harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/social/link/code", map[string]string{"linkToken": again}, "")
		if scalar[int64](harness, "SELECT count(*) FROM external_login WHERE subject = 'g-dung'") != 0 {
			t.Fatal("không được liên kết")
		}
	})
}

func Test_ac248_4_unlink_requires_reauthentication(t *testing.T) {
	harness := newHarness(t)
	login := decode[tokenResponse](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/social/login",
		map[string]string{"provider": "google", "code": fakeCode("g-1", "lan@gmail.com", true), "codeVerifier": verifier, "redirectUri": redirectURI}, ""))
	id := scalar[string](harness, "SELECT id::text FROM account WHERE email = 'lan@gmail.com'")
	harness.exec("INSERT INTO external_login (provider, subject, account_id) VALUES ('facebook', 'fb-1', '" + id + "')")
	status, content := harness.send(http.MethodDelete, "/auth/social/google", nil, harness.token(id, domain.KindCustomer, nil, 10*time.Minute, "google"))
	if status != http.StatusUnauthorized || !strings.Contains(string(content), "step_up_required") {
		t.Fatalf("%d %s", status, content)
	}
	harness.expect(http.StatusUnauthorized, http.MethodDelete, "/auth/social/google", nil, "")
	harness.expect(http.StatusNoContent, http.MethodDelete, "/auth/social/google", nil, login.AccessToken)
	if providers := scalar[[]string](harness, "SELECT array_agg(provider) FROM external_login"); !slices.Equal(providers, []string{"facebook"}) {
		t.Fatal(providers)
	}
	if scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'ExternalLoginUnlinked'") != 1 {
		t.Fatal("audit")
	}
	if _, content := harness.send(http.MethodDelete, "/auth/social/facebook", nil, login.AccessToken); !strings.Contains(string(content), "Identity.LastLoginMethod") {
		t.Fatalf("%s", content)
	}
	harness.expect(http.StatusNotFound, http.MethodDelete, "/auth/social/google", nil, login.AccessToken)
}

func TestDangNhapXaHoiTuChoi(t *testing.T) {
	harness := newHarness(t)
	post := func(provider, code, codeVerifier string) int {
		status, _ := harness.post("/auth/social/login", map[string]string{"provider": provider, "code": code, "codeVerifier": codeVerifier, "redirectUri": redirectURI}, "")
		return status
	}
	type testCase struct {
		name                         string
		provider, code, codeVerifier string
		want                         int
	}
	for _, testCase := range []testCase{
		{"sai PKCE verifier", "google", fakeCode("g-1", "a@b.vn", true), strings.ReplaceAll(verifier, "a", "b"), http.StatusUnauthorized},
		{"email chưa xác minh", "google", fakeCode("g-2", "c@d.vn", false), verifier, http.StatusBadRequest},
		{"không có email", "facebook", fakeCode("fb-3", "", true), verifier, http.StatusBadRequest},
		{"provider chưa bật", "github", fakeCode("gh-1", "e@f.vn", true), verifier, http.StatusNotFound},
		{"verifier sai dạng", "google", social.FakeCode("g-4", "g@h.vn", "ngan", true), "ngan", http.StatusBadRequest},
	} {
		if status := post(testCase.provider, testCase.code, testCase.codeVerifier); status != testCase.want {
			t.Errorf("%s = %d, muốn %d", testCase.name, status, testCase.want)
		}
	}
	if status, _ := harness.post("/auth/social/login", map[string]string{"provider": "google", "code": fakeCode("g-5", "x@y.vn", true),
		"codeVerifier": verifier, "redirectUri": "javascript:alert(1)"}, ""); status != http.StatusBadRequest {
		t.Fatal("redirect URI không phải http(s) tuyệt đối phải bị chặn")
	}
	if scalar[int64](harness, "SELECT count(*) FROM account") != 0 {
		t.Fatal("không được tạo tài khoản")
	}
}

func TestCauHinhProvider(t *testing.T) {
	for name, environment := range map[string]map[string]string{
		"google fake ở production":   {"SOCIAL_GOOGLE_PROVIDER": "fake"},
		"facebook fake ở production": {"SOCIAL_FACEBOOK_PROVIDER": "fake"},
		"google thiếu client id":     {"SOCIAL_GOOGLE_PROVIDER": "google"},
	} {
		for key, value := range environment {
			t.Setenv(key, value)
		}
		if _, err := socialProviders(true); err == nil {
			t.Errorf("%s phải lỗi", name)
		}
		for key := range environment {
			t.Setenv(key, "")
		}
	}
	t.Setenv("SOCIAL_GOOGLE_PROVIDER", "github")
	if _, err := socialProviders(false); err == nil {
		t.Fatal("provider lạ phải lỗi")
	}
	t.Setenv("SOCIAL_GOOGLE_PROVIDER", "")
	if providers, err := socialProviders(true); err != nil || len(providers) != 0 {
		t.Fatal("bỏ trống = tắt")
	}
	for key, value := range map[string]string{"SOCIAL_GOOGLE_PROVIDER": "google", "SOCIAL_GOOGLE_CLIENT_ID": "id", "SOCIAL_GOOGLE_CLIENT_SECRET": "s",
		"SOCIAL_FACEBOOK_PROVIDER": "facebook", "SOCIAL_FACEBOOK_CLIENT_ID": "id", "SOCIAL_FACEBOOK_CLIENT_SECRET": "s"} {
		t.Setenv(key, value)
	}
	providers, err := socialProviders(true)
	if err != nil || len(providers) != 2 || providers[0].Name() != "google" || providers[1].Name() != "facebook" {
		t.Fatal(providers, err)
	}
	t.Setenv("EMAIL_PROVIDER", "fake")
	t.Setenv("MFA_ENCRYPTION_KEY", "BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc=")
	if _, err := configure("development", "http://identity"); err != nil {
		t.Fatalf("dev cho email fake: %v", err)
	}
	if _, err := configure("production", "http://identity"); err == nil {
		t.Fatal("production phải từ chối email fake và khoá MFA từ biến môi trường (chỉ nhận Docker secret)")
	}
	t.Setenv("EMAIL_PROVIDER", "sendgrid")
	if _, err := configure("development", "http://identity"); err == nil {
		t.Fatal("email provider lạ phải lỗi")
	}
}

// Adapter Google gửi code + code_verifier + redirect_uri tới endpoint token rồi đọc sub/email/email_verified từ userinfo; provider
// từ chối code thì ok = false.
func TestAdapterOAuth(t *testing.T) {
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, r.URL.Path+"|"+string(body)+"|"+r.Header.Get("Authorization"))
		switch {
		case strings.HasSuffix(r.URL.Path, "/token") && strings.Contains(string(body), "code=bad"):
			w.WriteHeader(http.StatusBadRequest)
		case strings.HasSuffix(r.URL.Path, "/token"):
			_, _ = io.WriteString(w, `{"access_token":"at-1"}`)
		default:
			_, _ = io.WriteString(w, `{"sub":"g-1","email":"lan@gmail.com","email_verified":true}`)
		}
	}))
	defer server.Close()
	client := server.Client()
	client.Transport = rewriteHost{target: server.URL, next: http.DefaultTransport}
	google := social.NewGoogle(client, "cid", "secret")
	identity, ok := google.Exchange(context.Background(), "c0de", "v3rifier", "https://x/cb")
	if !ok || identity != (app.ExternalIdentity{Subject: "g-1", Email: "lan@gmail.com", EmailVerified: true}) {
		t.Fatal(identity, ok)
	}
	if !strings.Contains(calls[0], "code_verifier=v3rifier") || !strings.Contains(calls[0], "redirect_uri=https%3A%2F%2Fx%2Fcb") ||
		!strings.HasSuffix(calls[1], "|Bearer at-1") {
		t.Fatal(calls)
	}
	if _, ok := google.Exchange(context.Background(), "bad", "v", "https://x/cb"); ok {
		t.Fatal("provider từ chối code phải ok = false")
	}
}

// rewriteHost chuyển mọi request (vd. tới oauth2.googleapis.com) sang server test.
type rewriteHost struct {
	target string
	next   http.RoundTripper
}

func (rewrite rewriteHost) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	targetRequest, _ := http.NewRequest(request.Method, rewrite.target+request.URL.Path, nil)
	clone.URL = targetRequest.URL
	clone.Host = targetRequest.URL.Host
	return rewrite.next.RoundTrip(clone)
}
