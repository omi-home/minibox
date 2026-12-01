package main

import (
	"context"
	"crypto/sha256"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"minibox/pkg/authn"
	"minibox/pkg/authz"
	"minibox/pkg/httpx"
	"minibox/services/identity/internal/domain"
)

func TestDangNhapMatKhau(t *testing.T) {
	harness := newHarness(t)
	staffID := harness.addAccount(domain.KindStaff, "an@minibox.vn", "kho.an", true, true)

	t.Run("đúng mật khẩu (email hoặc username, không phân biệt hoa thường) mở phiên amr=pwd", func(t *testing.T) {
		tokens := harness.mustLogin(" An@Minibox.VN ")
		if !slices.Equal(tokens.AuthMethods, []string{"pwd"}) || !tokens.MfaRequired {
			t.Fatalf("%+v (nhân viên chỉ mật khẩu phải MfaRequired)", tokens)
		}
		harness.mustLogin("kho.an")
	})

	t.Run("ac195_2 sai mật khẩu, tài khoản không tồn tại và mật khẩu quá dài trả cùng một lỗi", func(t *testing.T) {
		_, _, wrong := harness.login("an@minibox.vn", "sai-mat-khau-123", "10.0.9.1")
		_, _, unknown := harness.login("khong-co@minibox.vn", password, "10.0.9.2")
		status, _, tooLong := harness.login("an@minibox.vn", strings.Repeat("a", domain.PasswordMaxLength+1), "10.0.9.3")
		if wrong != domain.ErrInvalidCredentials.Code || unknown != wrong || tooLong != wrong || status != http.StatusUnprocessableEntity {
			t.Fatalf("%s | %s | %s (%d)", wrong, unknown, tooLong, status)
		}
		harness.mustLogin("an@minibox.vn") // xoá bộ đếm của định danh cho các test sau
	})

	t.Run("bộ đếm lưu bản băm định danh; sai mật khẩu ghi audit LoginFailed", func(t *testing.T) {
		if count := scalar[int64](harness, "SELECT count(*) FROM login_throttle WHERE key LIKE '%minibox%'"); count != 0 {
			t.Fatalf("%d khoá chứa định danh thô", count)
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'LoginFailed' AND actor = 'system' AND aggregate_id = '"+staffID+"'"); count != 2 {
			t.Fatalf("audit LoginFailed = %d (sai mật khẩu + mật khẩu quá dài ở ac195_2)", count)
		}
	})

	t.Run("IP sai dạng bị chặn trước khi đếm sai", func(t *testing.T) {
		before := scalar[int64](harness, "SELECT count(*) FROM login_throttle")
		for _, ip := range []string{"", "khong-phai-ip"} {
			if status, _, code := harness.login("an@minibox.vn", "sai", ip); status != http.StatusBadRequest || code != "Validation.Failed" {
				t.Errorf("ip %q = %d %s", ip, status, code)
			}
		}
		if after := scalar[int64](harness, "SELECT count(*) FROM login_throttle"); after != before {
			t.Fatal("request sai dạng không được đếm sai")
		}
	})
}

func Test_ac195_3_account_lockout_escalates(t *testing.T) {
	harness := newHarness(t)
	harness.addAccount(domain.KindStaff, "an@minibox.vn", "", true, true)
	login := func(loginPassword, ip string) string {
		_, _, code := harness.login("an@minibox.vn", loginPassword, ip)
		return code
	}
	for i := range domain.AccountThreshold { // mỗi lần một IP khác: khoá theo tài khoản, không theo IP
		if code := login("sai-mat-khau-123", "10.0.1."+strconv.Itoa(i)); code != domain.ErrInvalidCredentials.Code {
			t.Fatal(code)
		}
	}
	if code := login(password, "10.0.2.1"); code != domain.ErrLoginThrottled.Code {
		t.Fatalf("phải khoá: %s", code)
	}
	harness.clock.Advance(domain.BaseLock)
	if code := login("sai-mat-khau-123", "10.0.2.2"); code != domain.ErrInvalidCredentials.Code {
		t.Fatal(code)
	}
	harness.clock.Advance(domain.BaseLock) // lần vượt thứ hai khoá 2 phút
	if code := login(password, "10.0.2.3"); code != domain.ErrLoginThrottled.Code {
		t.Fatalf("khoá phải tăng gấp đôi: %s", code)
	}
	harness.clock.Advance(domain.BaseLock)
	if code := login(password, "10.0.2.4"); code != "" {
		t.Fatalf("hết khoá phải vào được: %s", code)
	}
	if code := login("sai-mat-khau-123", "10.0.0.1"); code != domain.ErrInvalidCredentials.Code {
		t.Fatalf("đúng mật khẩu phải xoá bộ đếm: %s", code)
	}
}

func Test_ac195_3_ip_lockout(t *testing.T) {
	harness := newHarness(t)
	harness.addAccount(domain.KindStaff, "an@minibox.vn", "", true, true)
	for i := range domain.IPThreshold {
		harness.login("do-tim-"+strconv.Itoa(i)+"@minibox.vn", "sai-mat-khau-123", "10.9.9.9")
	}
	if _, _, code := harness.login("an@minibox.vn", password, "10.9.9.9"); code != domain.ErrLoginThrottled.Code {
		t.Fatalf("IP phải bị khoá: %s", code)
	}
	harness.mustLogin("an@minibox.vn")
	// IPv6 gom theo /64: đổi địa chỉ trong cùng dải không né được khoá (finding 173.59).
	for i := range domain.IPThreshold {
		harness.login("v6-"+strconv.Itoa(i)+"@minibox.vn", "sai-mat-khau-123", "2001:db8:1:2::"+strconv.FormatInt(int64(i+1), 16))
	}
	if _, _, code := harness.login("an@minibox.vn", password, "2001:db8:1:2:ffff::1"); code != domain.ErrLoginThrottled.Code {
		t.Fatalf("cùng dải /64 phải bị khoá: %s", code)
	}
}

func Test_ac173_58_concurrent_failures_counted(t *testing.T) {
	harness := newHarness(t)
	harness.addAccount(domain.KindStaff, "an@minibox.vn", "", true, true)
	codes := make([]string, domain.AccountThreshold)
	var waitGroup sync.WaitGroup
	for i := range codes {
		waitGroup.Go(func() { _, _, codes[i] = harness.login("an@minibox.vn", "sai-mat-khau-123", "10.0.3."+strconv.Itoa(i)) })
	}
	waitGroup.Wait()
	for _, code := range codes {
		if code != domain.ErrInvalidCredentials.Code {
			t.Fatalf("codes = %v", codes)
		}
	}
	if _, _, code := harness.login("an@minibox.vn", password, "10.0.3.9"); code != domain.ErrLoginThrottled.Code {
		t.Fatalf("đăng nhập sai song song phải đếm đủ: %s", code)
	}
}

func TestRefreshToken(t *testing.T) {
	harness := newHarness(t)
	customerID := harness.addAccount(domain.KindCustomer, "khach@minibox.vn", "", true, true)
	harness.addAccount(domain.KindStaff, "an@minibox.vn", "", true, true)

	t.Run("xoay vòng: token mới khác token cũ, giữ amr; khách trượt 30 ngày; DB chỉ lưu bản băm", func(t *testing.T) {
		first := harness.mustLogin("khach@minibox.vn")
		harness.clock.Advance(time.Minute)
		status, second := harness.refresh(first.RefreshToken)
		if status != http.StatusOK || second.RefreshToken == first.RefreshToken || !slices.Equal(second.AuthMethods, []string{"pwd"}) ||
			!second.RefreshTokenExpiresAt.Equal(harness.clock.Now().Add(30*24*time.Hour)) {
			t.Fatalf("%d %+v", status, second)
		}
		hash := sha256.Sum256([]byte(first.RefreshToken))
		if count := scalar[int64](harness, "SELECT count(*) FROM refresh_token WHERE token_hash = decode('"+hexString(hash[:])+"', 'hex')"); count != 1 {
			t.Fatal("phải lưu đúng bản băm SHA-256")
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM refresh_token WHERE family_expires_at IS NOT NULL AND account_id = '"+customerID+"'"); count != 0 {
			t.Fatal("phiên khách không có hạn tuyệt đối")
		}
	})

	t.Run("ac195_5 dùng lại refresh token đã xoay thu hồi cả chuỗi (kể cả token cũ đã hết hạn) và ghi audit", func(t *testing.T) {
		first := harness.mustLogin("an@minibox.vn")
		_, second := harness.refresh(first.RefreshToken)
		harness.clock.Advance(31 * time.Minute) // token cũ đã hết hạn vẫn bị coi là dùng lại (173.54)
		if status, _ := harness.refresh(first.RefreshToken); status != http.StatusUnauthorized {
			t.Fatal(status)
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'SessionRevoked' AND payload->>'reason' = 'reuse'"); count != 1 {
			t.Fatalf("audit reuse = %d", count)
		}
		if status, _ := harness.refresh(second.RefreshToken); status != http.StatusUnauthorized {
			t.Fatal("token mới nhất của chuỗi cũng phải bị thu hồi")
		}
	})

	t.Run("ac195_6 phiên nhân viên hết hạn sau 30 phút không hoạt động", func(t *testing.T) {
		token := harness.mustLogin("an@minibox.vn").RefreshToken
		for range 2 {
			harness.clock.Advance(29 * time.Minute)
			status, next := harness.refresh(token)
			if status != http.StatusOK {
				t.Fatal("còn hoạt động thì gia hạn")
			}
			token = next.RefreshToken
		}
		harness.clock.Advance(30 * time.Minute)
		if status, _ := harness.refresh(token); status != http.StatusUnauthorized {
			t.Fatal(status)
		}
	})

	t.Run("ac195_6 phiên nhân viên tối đa 8 giờ dù vẫn hoạt động", func(t *testing.T) {
		start := harness.clock.Now()
		token := harness.mustLogin("an@minibox.vn").RefreshToken
		for range 16 { // 16 × 29 phút = 7 giờ 44 phút
			harness.clock.Advance(29 * time.Minute)
			status, next := harness.refresh(token)
			if status != http.StatusOK || next.RefreshTokenExpiresAt.After(start.Add(8*time.Hour)) {
				t.Fatalf("%d %v", status, next.RefreshTokenExpiresAt)
			}
			token = next.RefreshToken
		}
		harness.clock.Set(start.Add(8 * time.Hour))
		if status, _ := harness.refresh(token); status != http.StatusUnauthorized {
			t.Fatal(status)
		}
	})

	t.Run("ac195_7 đăng xuất thu hồi refresh token; phiên khác không bị ảnh hưởng", func(t *testing.T) {
		harness.clock.Set(time.Now().UTC())
		other := harness.mustLogin("an@minibox.vn")
		_, current := harness.refresh(harness.mustLogin("an@minibox.vn").RefreshToken)
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/logout", map[string]string{"refreshToken": current.RefreshToken}, "")
		if status, _ := harness.refresh(current.RefreshToken); status != http.StatusUnauthorized {
			t.Fatal("token đã đăng xuất phải hết hiệu lực")
		}
		if status, _ := harness.refresh(other.RefreshToken); status != http.StatusOK {
			t.Fatal("phiên khác phải còn")
		}
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/logout", map[string]string{"refreshToken": "khong-ton-tai"}, "")
	})

	t.Run("token không tồn tại, rỗng hoặc quá dài trả cùng lỗi chung (173.53)", func(t *testing.T) {
		for _, token := range []string{"khong-ton-tai", "", strings.Repeat("a", 1000)} {
			if status, _ := harness.refresh(token); status != http.StatusUnauthorized {
				t.Errorf("token %.10q = %d", token, status)
			}
		}
		if status, _ := harness.post("/auth/refresh", map[string]any{"refreshToken": nil}, ""); status >= 500 {
			t.Fatal("client sai hợp đồng không được 500")
		}
	})
}

func hexString(data []byte) string {
	const digits = "0123456789abcdef"
	result := make([]byte, 0, len(data)*2)
	for _, value := range data {
		result = append(result, digits[value>>4], digits[value&0x0F])
	}
	return string(result)
}

// otherService giả lập service khác kiểm token qua JWKS của identity (authn.NewVerifier tải /.well-known/jwks.json qua HTTP):
// GET /me cần đăng nhập (nhân viên phải có mfa), GET /wh/{id} cần inventory.adjustment.approve ở kho id.
func otherService(t *testing.T, issuer string) *httptest.Server {
	t.Helper()
	verifier, err := authn.NewVerifier(issuer)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /me", httpx.Guard(authz.Authenticated)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))
	mux.Handle("GET /wh/{id}", httpx.Guard(authz.Permission("inventory.adjustment.approve"))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := authz.Ensure(r.Context(), "inventory.adjustment.approve", "wh:"+r.PathValue("id")); err != nil {
			httpx.WriteProblem(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})))
	server := httptest.NewServer(authn.Middleware(verifier)(mux))
	t.Cleanup(server.Close)
	return server
}

func call(t *testing.T, server *httptest.Server, path, token string) (int, string) {
	t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+path, nil)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

func TestAccessTokenVaJWKS(t *testing.T) {
	harness := newHarness(t)
	other := otherService(t, harness.server.URL)

	t.Run("ac195_4 service khác kiểm được chữ ký access token qua JWKS và đọc sub", func(t *testing.T) {
		if status, body := call(t, other, "/me", harness.token("acc-1", domain.KindStaff, nil, 0)); status != http.StatusOK {
			t.Fatalf("%d %s", status, body)
		}
	})

	t.Run("ac200_1 access token nhân viên chỉ có amr pwd (JWT thật) bị 403 mfa_required", func(t *testing.T) {
		status, body := call(t, other, "/me", harness.token("acc-1", domain.KindStaff, nil, 0, "pwd"))
		if status != http.StatusForbidden || !strings.Contains(body, authz.ErrMFARequired.Code) {
			t.Fatalf("%d %s", status, body)
		}
	})

	t.Run("ac203_2 ac203_3 claim perms của access token thật: thiếu quyền hoặc sai kho → 403, đúng kho → 204", func(t *testing.T) {
		token := harness.token("acc-1", domain.KindStaff, map[string][]string{"wh:2": {"inventory.adjustment.approve"}}, 0)
		for path, want := range map[string]int{"/wh/2": http.StatusNoContent, "/wh/1": http.StatusForbidden} {
			if status, _ := call(t, other, path, token); status != want {
				t.Errorf("%s = %d, muốn %d", path, status, want)
			}
		}
		if status, _ := call(t, other, "/wh/2", harness.token("acc-1", domain.KindStaff, nil, 0)); status != http.StatusForbidden {
			t.Fatal("không có quyền phải 403")
		}
	})

	t.Run("ac195_4 access token quá 5 phút bị từ chối 401", func(t *testing.T) {
		now := harness.clock.Now()
		harness.clock.Set(now.Add(-6 * time.Minute))
		expired := harness.token("acc-1", domain.KindStaff, nil, 0)
		harness.clock.Set(now)
		if status, _ := call(t, other, "/me", expired); status != http.StatusUnauthorized {
			t.Fatal(status)
		}
	})

	t.Run("token sửa payload, ký bởi key ring khác, thiếu token → 401", func(t *testing.T) {
		parts := strings.Split(harness.token("acc-1", domain.KindStaff, nil, 0), ".")
		last := parts[1][len(parts[1])-2]
		replacement := byte('A')
		if last == 'A' {
			replacement = 'B'
		}
		tampered := parts[0] + "." + parts[1][:len(parts[1])-2] + string(replacement) + parts[1][len(parts[1])-1:] + "." + parts[2]
		foreign := newHarness(t).token("acc-1", domain.KindStaff, nil, 0)
		for name, token := range map[string]string{"sửa payload": tampered, "khoá khác": foreign, "thiếu token": ""} {
			if status, _ := call(t, other, "/me", token); status != http.StatusUnauthorized {
				t.Errorf("%s = %d", name, status)
			}
		}
	})

	t.Run("discovery trỏ jwks_uri; JWKS chỉ có khoá công khai EC P-256", func(t *testing.T) {
		discovery := harness.expect(http.StatusOK, http.MethodGet, "/.well-known/openid-configuration", nil, "")
		if !strings.Contains(string(discovery), `"jwks_uri":"`+harness.server.URL+`/.well-known/jwks.json"`) {
			t.Fatalf("%s", discovery)
		}
		jwks := string(harness.expect(http.StatusOK, http.MethodGet, "/.well-known/jwks.json", nil, ""))
		if !strings.Contains(jwks, `"crv":"P-256"`) || strings.Contains(jwks, `"d"`) {
			t.Fatal(jwks)
		}
	})

	t.Run("173.52 173.78 identity tự kiểm token: sai aud/iss/alg trên đường /admin bị 401", func(t *testing.T) {
		foreignIssuer := newHarness(t) // iss = URL khác
		owner := map[string][]string{"*": {domain.AssignmentManagePermission}}
		path := "/admin/accounts/" + harness.addAccount(domain.KindStaff, "x@minibox.vn", "", false, true) + "/assignments"
		for name, token := range map[string]string{
			"iss khác":  foreignIssuer.token("acc-1", domain.KindStaff, owner, 0),
			"alg none":  "eyJhbGciOiJub25lIn0.eyJzdWIiOiJhY2MtMSJ9.",
			"không JWT": "abc.def.ghi",
		} {
			if status, _ := harness.post(path, map[string]string{"role": "qc", "scope": "*"}, token); status != http.StatusUnauthorized {
				t.Errorf("%s = %d", name, status)
			}
		}
	})
}

func TestMFA(t *testing.T) {
	harness := newHarness(t)
	staffID := harness.addAccount(domain.KindStaff, "an@minibox.vn", "", true, true)

	t.Run("lệnh MFA không có người gọi đăng nhập → 401", func(t *testing.T) {
		harness.expect(http.StatusUnauthorized, http.MethodPost, "/auth/mfa/enrollment", nil, "")
		harness.expect(http.StatusUnauthorized, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": "123456"}, "")
	})

	login := harness.mustLogin("an@minibox.vn")

	t.Run("ac200_2 chưa đăng ký thì MfaNotEnrolled", func(t *testing.T) {
		content := harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": "123456"}, login.AccessToken)
		if decode[problem](t, content).Code != domain.ErrMFANotEnrolled.Code {
			t.Fatalf("%s", content)
		}
	})

	t.Run("mã rỗng hoặc quá dài bị chặn, không đếm sai", func(t *testing.T) {
		for _, code := range []string{"", strings.Repeat("1", 1000)} {
			harness.expect(http.StatusBadRequest, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": code}, login.AccessToken)
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM login_throttle WHERE key LIKE 'mfa:%'"); count != 0 {
			t.Fatal("request sai dạng không được đếm sai")
		}
	})

	var secret string
	var recoveryCodes []string
	t.Run("đăng ký trả secret + otpauth URI; xác nhận đúng mã trả 10 mã khôi phục và ghi audit MfaEnabled", func(t *testing.T) {
		enrollment := decode[struct{ Secret, OtpauthUri string }](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/enrollment", nil, login.AccessToken))
		if !strings.HasPrefix(enrollment.OtpauthUri, "otpauth://totp/Minibox:an%40minibox.vn?secret="+enrollment.Secret) {
			t.Fatal(enrollment.OtpauthUri)
		}
		harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/mfa/enrollment/confirm", map[string]string{"code": "000000"}, login.AccessToken)
		recoveryCodes = decode[[]string](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/enrollment/confirm",
			map[string]string{"code": harness.totpNow(enrollment.Secret)}, login.AccessToken))
		if len(slices.Compact(slices.Sorted(slices.Values(recoveryCodes)))) != domain.RecoveryCodeCount {
			t.Fatalf("mã khôi phục = %v", recoveryCodes)
		}
		content := harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/mfa/enrollment", nil, login.AccessToken)
		if decode[problem](t, content).Code != domain.ErrMFAAlreadyEnrolled.Code {
			t.Fatalf("%s", content)
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'MfaEnabled' AND aggregate_id = '"+staffID+"' AND actor = '"+staffID+"'"); count != 1 {
			t.Fatal("audit MfaEnabled")
		}
		secret = enrollment.Secret
		harness.clock.Advance(domain.TOTPStep)
	})

	t.Run("ac200_2 mã sai bị từ chối; mã đúng cấp phiên amr pwd+mfa, auth_time mới, không phát lại cùng mã", func(t *testing.T) {
		harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": "000000"}, login.AccessToken)
		code := harness.totpNow(secret)
		tokens := decode[tokenResponse](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/verify",
			map[string]string{"code": code, "refreshToken": login.RefreshToken}, login.AccessToken))
		if !slices.Equal(tokens.AuthMethods, []string{"pwd", "mfa"}) || tokens.MfaRequired {
			t.Fatalf("%+v", tokens)
		}
		if latest := scalar[time.Time](harness, "SELECT max(auth_time) FROM refresh_token WHERE account_id = '"+staffID+"'"); !latest.Equal(harness.clock.Now()) {
			t.Fatalf("auth_time = %v, muốn %v", latest, harness.clock.Now())
		}
		harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": code}, login.AccessToken)
		if status, _ := harness.refresh(login.RefreshToken); status != http.StatusUnauthorized {
			t.Fatal("phiên chỉ mật khẩu phải bị thu hồi khi xác minh MFA")
		}
	})

	t.Run("ac200_3 mỗi mã khôi phục chỉ dùng được một lần (không phân biệt hoa thường)", func(t *testing.T) {
		tokens := decode[tokenResponse](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/verify",
			map[string]string{"code": strings.ToLower(recoveryCodes[0])}, login.AccessToken))
		if !slices.Contains(tokens.AuthMethods, "mfa") {
			t.Fatal(tokens.AuthMethods)
		}
		harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": recoveryCodes[0]}, login.AccessToken)
		harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": recoveryCodes[1]}, login.AccessToken)
	})

	t.Run("ac200_4 secret TOTP lưu mã hoá AES-GCM, mã khôi phục lưu bản băm; chép sang tài khoản khác không giải mã được", func(t *testing.T) {
		stored := scalar[[]byte](harness, "SELECT secret_enc FROM mfa_totp WHERE account_id = '"+staffID+"'")
		if len(stored) != 12+16+domain.TOTPSecretLength {
			t.Fatalf("độ dài %d", len(stored))
		}
		normalized, _ := domain.NormalizeRecoveryCode(recoveryCodes[2])
		hash := sha256.Sum256([]byte(normalized))
		if count := scalar[int64](harness, "SELECT count(*) FROM mfa_recovery_code WHERE account_id = '"+staffID+"' AND code_hash = decode('"+hexString(hash[:])+"', 'hex')"); count != 1 {
			t.Fatal("mã khôi phục phải lưu SHA-256 của mã chuẩn hoá")
		}
		otherID := harness.addAccount(domain.KindStaff, "binh@minibox.vn", "", false, true)
		harness.exec("INSERT INTO mfa_totp (account_id, secret_enc, confirmed_at) SELECT '" + otherID + "', secret_enc, confirmed_at FROM mfa_totp WHERE account_id = '" + staffID + "'")
		otherToken := harness.token(otherID, domain.KindStaff, nil, 0, "pwd")
		// Secret hỏng/không giải mã được: tính như sai mã (422), không 500 (finding 173.61).
		harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": harness.totpNow(secret)}, otherToken)
	})

	t.Run("sai mã liên tiếp bị khoá tạm như đăng nhập (bộ đếm còn lại dù lệnh trả lỗi)", func(t *testing.T) {
		for range domain.AccountThreshold {
			harness.post("/auth/mfa/verify", map[string]string{"code": "000000"}, login.AccessToken)
		}
		harness.clock.Advance(domain.TOTPStep)
		content := harness.expect(http.StatusUnprocessableEntity, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": harness.totpNow(secret)}, login.AccessToken)
		if decode[problem](t, content).Code != domain.ErrMFAThrottled.Code {
			t.Fatalf("%s", content)
		}
	})
}

// Hai lần xác minh song song cùng mã TOTP: chỉ một lần thành công (khoá dòng tài khoản + chống phát lại, finding 173.65).
func TestMFASongSongCungMaChiMotLanThanhCong(t *testing.T) {
	harness := newHarness(t)
	harness.addAccount(domain.KindCustomer, "khach@minibox.vn", "", true, true)
	login := harness.mustLogin("khach@minibox.vn")
	secret, _ := harness.enroll(login.AccessToken)
	code := harness.totpNow(secret)
	statuses := make([]int, 4)
	var waitGroup sync.WaitGroup
	for i := range statuses {
		waitGroup.Go(func() {
			statuses[i], _ = harness.post("/auth/mfa/verify", map[string]string{"code": code}, login.AccessToken)
		})
	}
	waitGroup.Wait()
	if successes := len(slices.DeleteFunc(slices.Clone(statuses), func(status int) bool { return status != http.StatusOK })); successes != 1 {
		t.Fatalf("statuses = %v, muốn đúng một 200", statuses)
	}
}

func TestLuongPhienQuaAPI(t *testing.T) {
	harness := newHarness(t)
	staffID := harness.addAccount(domain.KindStaff, "an@minibox.vn", "", true, true)
	var recovery []string

	t.Run("đăng nhập → đăng ký MFA → MFA (pwd+mfa, thu hồi phiên cũ) → làm mới xoay → đăng xuất thu hồi", func(t *testing.T) {
		login := harness.mustLogin("AN@minibox.vn")
		_, recovery = harness.enroll(login.AccessToken)
		harness.expect(http.StatusUnauthorized, http.MethodPost, "/auth/mfa/verify", map[string]string{"code": recovery[0], "refreshToken": login.RefreshToken}, "")
		mfa := decode[tokenResponse](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/verify",
			map[string]string{"code": recovery[0], "refreshToken": login.RefreshToken}, login.AccessToken))
		if status, _ := harness.refresh(login.RefreshToken); status != http.StatusUnauthorized {
			t.Fatal("phiên pwd cũ phải bị thu hồi")
		}
		status, refreshed := harness.refresh(mfa.RefreshToken)
		if status != http.StatusOK || refreshed.RefreshToken == mfa.RefreshToken || !slices.Equal(refreshed.AuthMethods, []string{"pwd", "mfa"}) {
			t.Fatalf("%d %+v", status, refreshed)
		}
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/logout", map[string]string{"refreshToken": refreshed.RefreshToken}, "")
		if status, _ := harness.refresh(refreshed.RefreshToken); status != http.StatusUnauthorized {
			t.Fatal("đăng xuất phải thu hồi")
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'SessionRevoked' AND aggregate_id = '"+staffID+"'"); count != 2 {
			t.Fatalf("SessionRevoked = %d (mfa + logout)", count)
		}
	})

	t.Run("173.170 refresh token của tài khoản khác gửi kèm mfa/verify không bị thu hồi", func(t *testing.T) {
		harness.addAccount(domain.KindCustomer, "khach@minibox.vn", "", true, true)
		victim := harness.mustLogin("khach@minibox.vn")
		staff := harness.mustLogin("an@minibox.vn")
		harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/verify",
			map[string]string{"code": recovery[1], "refreshToken": victim.RefreshToken}, staff.AccessToken)
		if status, _ := harness.refresh(victim.RefreshToken); status != http.StatusOK {
			t.Fatal("phiên của tài khoản khác phải còn")
		}
	})
}

func Test_ac208_1_mfa_enrollment(t *testing.T) {
	harness := newHarness(t)
	harness.addAccount(domain.KindStaff, "an@minibox.vn", "", true, true)
	harness.expect(http.StatusUnauthorized, http.MethodPost, "/auth/mfa/enrollment", nil, "")
	login := harness.mustLogin("an@minibox.vn")
	enrollment := decode[struct{ Secret, OtpauthUri string }](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/enrollment", nil, login.AccessToken))
	if !strings.HasPrefix(enrollment.OtpauthUri, "otpauth://totp/") {
		t.Fatal(enrollment.OtpauthUri)
	}
	codes := decode[[]string](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/enrollment/confirm",
		map[string]string{"code": harness.totpNow(enrollment.Secret)}, login.AccessToken))
	if len(codes) != domain.RecoveryCodeCount {
		t.Fatal(codes)
	}
	if _, content := harness.post("/auth/mfa/enrollment", nil, login.AccessToken); !strings.Contains(string(content), "Identity.MfaAlreadyEnrolled") {
		t.Fatalf("%s", content)
	}
}

func Test_ac247_4_customer_enables_and_disables_mfa(t *testing.T) {
	harness := newHarness(t)
	harness.addAccount(domain.KindCustomer, "khach@minibox.vn", "", true, true)
	first := harness.mustLogin("khach@minibox.vn")
	if first.MfaRequired {
		t.Fatal("khách chưa bật MFA không MfaRequired")
	}
	_, recovery := harness.enroll(first.AccessToken)
	pwdOnly := harness.mustLogin("khach@minibox.vn")
	if !slices.Equal(pwdOnly.AuthMethods, []string{"pwd"}) || !pwdOnly.MfaRequired {
		t.Fatalf("%+v", pwdOnly)
	}
	status, content := harness.post("/auth/mfa/disable", nil, pwdOnly.AccessToken)
	if status != http.StatusUnauthorized || !strings.Contains(string(content), "step_up_required") {
		t.Fatalf("phiên chỉ mật khẩu phải 401 step_up_required: %d %s", status, content)
	}
	mfa := decode[tokenResponse](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/verify",
		map[string]string{"code": recovery[0], "refreshToken": pwdOnly.RefreshToken}, pwdOnly.AccessToken))
	if mfa.MfaRequired {
		t.Fatal("phiên MFA không MfaRequired")
	}
	harness.expect(http.StatusNoContent, http.MethodPost, "/auth/mfa/disable", nil, mfa.AccessToken)
	if scalar[int64](harness, "SELECT count(*) FROM mfa_totp") != 0 || scalar[int64](harness, "SELECT count(*) FROM mfa_recovery_code") != 0 ||
		scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'MfaDisabled'") != 1 {
		t.Fatal("tắt MFA phải xoá secret, mã khôi phục và ghi audit")
	}
	if harness.mustLogin("khach@minibox.vn").MfaRequired {
		t.Fatal("đã tắt MFA thì đăng nhập không đòi MFA")
	}
	if _, content := harness.post("/auth/mfa/disable", nil, mfa.AccessToken); !strings.Contains(string(content), "Identity.MfaNotEnrolled") {
		t.Fatalf("%s", content)
	}
}

func TestNhanVienKhongTuTatMFA(t *testing.T) {
	harness := newHarness(t)
	harness.addAccount(domain.KindStaff, "an@minibox.vn", "", true, true)
	pwdOnly := harness.mustLogin("an@minibox.vn")
	_, recovery := harness.enroll(pwdOnly.AccessToken)
	mfa := decode[tokenResponse](t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/verify",
		map[string]string{"code": recovery[0], "refreshToken": pwdOnly.RefreshToken}, pwdOnly.AccessToken))
	status, content := harness.post("/auth/mfa/disable", nil, mfa.AccessToken)
	if status != http.StatusForbidden || !strings.Contains(string(content), "Identity.MfaRequiredForStaff") {
		t.Fatalf("%d %s", status, content)
	}
	if scalar[int64](harness, "SELECT count(*) FROM mfa_totp WHERE confirmed_at IS NOT NULL") != 1 {
		t.Fatal("MFA nhân viên phải còn")
	}
	// Phiên nhân viên chưa mfa chỉ dùng được route MFA: /me/preferences → 403 mfa_required.
	if status, content := harness.send(http.MethodGet, "/me/preferences", nil, pwdOnly.AccessToken); status != http.StatusForbidden ||
		!strings.Contains(string(content), "mfa_required") {
		t.Fatalf("%d %s", status, content)
	}
}
