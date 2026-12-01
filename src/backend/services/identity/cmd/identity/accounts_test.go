package main

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	database "minibox/database/schemas/identity"
	"minibox/pkg/migrate"
	"minibox/pkg/outbox"
	"minibox/services/identity/contracts"
	"minibox/services/identity/internal/domain"
)

// register gửi POST /auth/register (username/email rỗng = null), trả mã và mã lỗi.
func (harness *harness) register(emailAddress, username, registerPassword, ip string) (int, string) {
	harness.t.Helper()
	body := map[string]any{"email": nil, "username": nil, "password": registerPassword, "ip": ip}
	if emailAddress != "" {
		body["email"] = emailAddress
	}
	if username != "" {
		body["username"] = username
	}
	status, content := harness.post("/auth/register", body, "")
	if status == http.StatusNoContent {
		return status, ""
	}
	return status, decode[problem](harness.t, content).Code
}

func (harness *harness) mustRegister(emailAddress, ip string) {
	harness.t.Helper()
	if status, code := harness.register(emailAddress, "", password, ip); status != http.StatusNoContent {
		harness.t.Fatalf("đăng ký %s = %d %s", emailAddress, status, code)
	}
}

func Test_ac247_1_register_creates_unverified_customer_and_sends_code(t *testing.T) {
	harness := newHarness(t)
	start := harness.clock.Now()
	status, content := harness.post("/auth/register", map[string]any{"email": " Lan@Minibox.VN ", "username": "lan.nguyen", "password": password, "ip": "10.0.0.1"}, "")
	if status != http.StatusNoContent || len(content) != 0 {
		t.Fatalf("%d %s (không trả id: phản hồi như nhau dù tài khoản đã có)", status, content)
	}
	if got := scalar[string](harness, "SELECT kind || '|' || username || '|' || CASE WHEN email_verified_at IS NULL THEN 'unverified' ELSE 'verified' END"+
		" || '|' || split_part(password_hash, '$', 2) FROM account WHERE email = 'lan@minibox.vn'"); got != "customer|lan.nguyen|unverified|argon2id" {
		t.Fatal(got)
	}
	harness.mustLogin("lan.nguyen")
	harness.mustLogin("LAN@minibox.vn")
	mails := harness.mail.Sent()
	if len(mails) != 1 || mails[0].To != "lan@minibox.vn" || !regexp.MustCompile(`Mã xác minh email của bạn: \d{6}`).MatchString(mails[0].Body) ||
		!strings.Contains(mails[0].Body, "http://shop.test/verify-email?token=") {
		t.Fatalf("%+v", mails)
	}
	expiresAt := scalar[time.Time](harness, "SELECT v.expires_at FROM email_verification v JOIN account a ON a.id = v.account_id WHERE a.email = 'lan@minibox.vn'")
	if !expiresAt.Equal(start.Add(10 * time.Minute)) {
		t.Fatalf("hạn mã = %v", expiresAt)
	}
}

func TestDangKy(t *testing.T) {
	harness := newHarness(t)

	t.Run("mật khẩu ngắn/phổ biến, email/username sai dạng (kể cả dạng số điện thoại) hoặc thiếu cả hai bị 400 và không ghi gì", func(t *testing.T) {
		type testCase struct{ email, username, password, want string }
		for _, testCase := range []testCase{
			{"a@minibox.vn", "", "ngan-qua", domain.ErrPasswordTooShort.Code},
			{"a@minibox.vn", "", "password123", domain.ErrPasswordTooCommon.Code},
			{"khong-phai-email", "", password, domain.ErrInvalidEmail.Code},
			{"", "A B", password, domain.ErrInvalidUsername.Code},
			{"", "", password, domain.ErrLoginRequired.Code},
			{"", "12345678", password, domain.ErrInvalidUsername.Code},
			{"", "0912.345.678", password, domain.ErrInvalidUsername.Code},
		} {
			if status, code := harness.register(testCase.email, testCase.username, testCase.password, "10.0.0.1"); status != http.StatusBadRequest || code != testCase.want {
				t.Errorf("%+v = %d %s", testCase, status, code)
			}
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM account"); count != 0 {
			t.Fatal(count)
		}
	})

	t.Run("đăng ký trùng email/username trả cùng kết quả như tài khoản mới, không tạo thêm, không đổi mật khẩu cũ, không gửi email", func(t *testing.T) {
		harness.register("lan@minibox.vn", "lan.nguyen", password, "10.0.0.1")
		hash := scalar[string](harness, "SELECT password_hash FROM account WHERE email = 'lan@minibox.vn'")
		for _, testCase := range [][2]string{{"LAN@minibox.vn", ""}, {"khac@minibox.vn", "lan.nguyen"}} {
			if status, _ := harness.register(testCase[0], testCase[1], "mat-khau-khac-hoan-toan", "10.0.0.2"); status != http.StatusNoContent {
				t.Fatal(status)
			}
		}
		harness.register("", "chi.username", password, "10.0.0.3")
		if scalar[int64](harness, "SELECT count(*) FROM account") != 2 || scalar[string](harness, "SELECT password_hash FROM account WHERE email = 'lan@minibox.vn'") != hash {
			t.Fatal("trùng không được tạo thêm hay đổi mật khẩu")
		}
		if mails := harness.mail.Sent(); len(mails) != 1 || mails[0].To != "lan@minibox.vn" {
			t.Fatalf("%+v", mails)
		}
	})

	t.Run("đăng ký quá nhiều lần từ một IP bị giới hạn tạm; IP khác vẫn được; hết khoá thì đăng ký lại được", func(t *testing.T) {
		for i := range domain.RegisterIPThreshold {
			if status, _ := harness.register("spam"+strconv.Itoa(i)+"@minibox.vn", "", password, "10.9.9.9"); status != http.StatusNoContent {
				t.Fatal(status)
			}
		}
		if _, code := harness.register("them@minibox.vn", "", password, "10.9.9.9"); code != domain.ErrRegisterThrottled.Code {
			t.Fatal(code)
		}
		harness.mustRegister("khac-ip@minibox.vn", "10.0.0.5")
		harness.clock.Advance(2 * time.Hour)
		harness.mustRegister("sau@minibox.vn", "10.9.9.9")
		if scalar[int64](harness, "SELECT count(*) FROM account WHERE email = 'them@minibox.vn'") != 0 {
			t.Fatal("bị giới hạn thì không tạo")
		}
	})
}

func Test_ac247_3_phone_login_rejected_when_flag_off(t *testing.T) {
	harness := newHarness(t)
	harness.mustRegister("lan@minibox.vn", "10.0.0.1")
	for _, phone := range []string{"0912345678", "+84 912 345 678", "0912.345.678"} {
		if status, _, code := harness.login(phone, password, "10.0.0.1"); status != http.StatusBadRequest || code != domain.ErrPhoneLoginDisabled.Code {
			t.Errorf("%s = %d %s", phone, status, code)
		}
	}
	harness.mustLogin("lan@minibox.vn")
	enabled := newHarness(t, phoneLogin)
	if _, _, code := enabled.login("0912345678", password, "10.0.0.1"); code != domain.ErrInvalidCredentials.Code {
		t.Fatalf("cờ bật: đi tiếp luồng thường: %s", code)
	}
}

// capturePublisher giữ message relay gửi (thay RabbitMQ; publisher AMQP thật có test riêng ở pkg/outbox).
type capturePublisher struct{ messages []outbox.Message }

func (publisher *capturePublisher) Publish(_ context.Context, message outbox.Message) error {
	publisher.messages = append(publisher.messages, message)
	return nil
}

func Test_ac247_6_account_registered_published(t *testing.T) {
	harness := newHarness(t)
	harness.mustRegister("lan@minibox.vn", "10.0.0.1")
	harness.mustRegister("lan@minibox.vn", "10.0.0.2") // trùng: không phát
	publisher := &capturePublisher{}
	if _, err := outbox.NewRelay(harness.pool, publisher).RelayOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	id := scalar[string](harness, "SELECT id::text FROM account WHERE email = 'lan@minibox.vn'")
	if len(publisher.messages) != 1 || publisher.messages[0].Type != contracts.AccountRegisteredType {
		t.Fatalf("%+v", publisher.messages)
	}
	event := decode[contracts.AccountRegisteredV1](t, publisher.messages[0].Payload)
	if event.AccountID != id || event.Kind != "customer" {
		t.Fatalf("%+v", event)
	}
	if count := scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'AccountRegistered' AND aggregate_id = '"+id+"'"); count != 1 {
		t.Fatal(count)
	}
}

func Test_ac212_5_account_registered_matches_schema(t *testing.T) {
	harness := newHarness(t)
	schema := eventSchema(t, "identity.AccountRegistered.v1.json")
	harness.mustRegister("u-khach@minibox.vn", "10.0.0.1")
	_, _ = harness.post("/auth/social/login", map[string]string{"provider": "google", "code": fakeCode("g-schema", "u-social@minibox.vn", true),
		"codeVerifier": verifier, "redirectUri": redirectURI}, "")
	payloads := scalar[[]string](harness, "SELECT array_agg(payload::text ORDER BY id) FROM outbox WHERE type = '"+contracts.AccountRegisteredType+"'")
	if len(payloads) != 2 {
		t.Fatalf("payloads = %v", payloads)
	}
	for _, payload := range payloads {
		if err := validate(t, schema, payload); err != nil {
			t.Fatalf("%s: %v", payload, err)
		}
		if strings.Contains(payload, "minibox.vn") {
			t.Fatalf("message không được mang PII: %s", payload)
		}
	}
	t.Run("ac212_5 schema v1 chặn message lệch: thiếu trường, sai kind, thêm trường lạ", func(t *testing.T) {
		id := uuid.Must(uuid.NewV7()).String()
		for _, payload := range []string{`{"kind":"staff"}`, `{"accountId":"` + id + `","kind":"admin"}`,
			`{"accountId":"` + id + `","kind":"staff","email":"a@b.vn"}`, `{"accountId":"khong-phai-uuid","kind":"staff"}`} {
			if validate(t, schema, payload) == nil {
				t.Errorf("schema phải chặn %s", payload)
			}
		}
	})
}

func Test_ac247_2_code_and_link_expire_after_10_minutes(t *testing.T) {
	harness := newHarness(t)
	for i, address := range []string{"ma-kip@minibox.vn", "link-kip@minibox.vn", "ma-tre@minibox.vn", "link-tre@minibox.vn"} {
		harness.mustRegister(address, "10.0.0."+strconv.Itoa(i+1))
	}
	verify := func(body map[string]any) int {
		status, _ := harness.post("/auth/email/verify", body, "")
		return status
	}
	codeBody := func(address string) map[string]any {
		return map[string]any{"email": address, "code": harness.lastMatch(address, verificationCodePattern), "token": nil}
	}
	tokenBody := func(address string) map[string]any {
		return map[string]any{"email": nil, "code": nil, "token": harness.lastMatch(address, tokenPattern)}
	}
	harness.clock.Advance(10*time.Minute - time.Second)
	if verify(codeBody("ma-kip@minibox.vn")) != http.StatusNoContent || verify(tokenBody("link-kip@minibox.vn")) != http.StatusNoContent {
		t.Fatal("còn hạn phải xác minh được")
	}
	harness.clock.Advance(time.Second)
	if verify(codeBody("ma-tre@minibox.vn")) != http.StatusBadRequest || verify(tokenBody("link-tre@minibox.vn")) != http.StatusBadRequest {
		t.Fatal("đúng 10 phút phải hết hạn")
	}
	if verified := scalar[int64](harness, "SELECT count(*) FROM account WHERE email_verified_at IS NOT NULL"); verified != 2 {
		t.Fatal(verified)
	}
}

func TestXacMinhEmail(t *testing.T) {
	harness := newHarness(t)
	verify := func(address, code, token string) int {
		body := map[string]any{"email": nil, "code": nil, "token": nil}
		for key, value := range map[string]string{"email": address, "code": code, "token": token} {
			if value != "" {
				body[key] = value
			}
		}
		status, _ := harness.post("/auth/email/verify", body, "")
		return status
	}

	t.Run("xác minh bằng link: 204, xoá mã chờ, ghi audit EmailVerified; link dùng lại không còn hiệu lực", func(t *testing.T) {
		harness.mustRegister("lan@minibox.vn", "10.0.0.1")
		token := harness.lastMatch("lan@minibox.vn", tokenPattern)
		if verify("", "", token) != http.StatusNoContent || scalar[int64](harness, "SELECT count(*) FROM email_verification") != 0 ||
			scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'EmailVerified'") != 1 {
			t.Fatal("xác minh link")
		}
		if verify("", "", token) != http.StatusBadRequest || verify("lan@minibox.vn", "000000", "") != http.StatusNoContent {
			t.Fatal("link dùng lại hết hiệu lực; đã xác minh thì thành công không đổi gì")
		}
	})

	t.Run("sai mã 5 lần thì mã bị huỷ; mã của email này không xác minh được email khác", func(t *testing.T) {
		harness.mustRegister("binh@minibox.vn", "10.0.0.2")
		harness.mustRegister("khac@minibox.vn", "10.0.0.3")
		code := harness.lastMatch("binh@minibox.vn", verificationCodePattern)
		other := code
		if other == harness.lastMatch("khac@minibox.vn", verificationCodePattern) {
			other = "x"
		}
		if verify("khac@minibox.vn", other, "") != http.StatusBadRequest || verify("khong-co@minibox.vn", code, "") != http.StatusBadRequest {
			t.Fatal("mã chéo tài khoản phải bị từ chối")
		}
		wrong := "000000"
		if code == wrong {
			wrong = "111111"
		}
		for range domain.MaxFailedAttempts - 1 {
			verify("binh@minibox.vn", wrong, "")
		}
		if attempts := scalar[int32](harness, "SELECT failed_attempts FROM email_verification v JOIN account a ON a.id = v.account_id WHERE a.email = 'binh@minibox.vn'"); attempts != 4 {
			t.Fatal(attempts)
		}
		verify("binh@minibox.vn", wrong, "")
		if verify("binh@minibox.vn", code, "") != http.StatusBadRequest {
			t.Fatal("mã đúng sau 5 lần sai phải hết hiệu lực")
		}
	})

	t.Run("gửi lại cấp mã mới (mã cũ hết hiệu lực, hạn tính lại); email không có tài khoản trả 204, không gửi", func(t *testing.T) {
		harness.mustRegister("cuong@minibox.vn", "10.0.0.4")
		old := harness.lastMatch("cuong@minibox.vn", tokenPattern)
		harness.clock.Advance(8 * time.Minute)
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/email/resend", map[string]string{"email": "CUONG@minibox.vn", "ip": "10.0.0.4"}, "")
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/email/resend", map[string]string{"email": "khong-co@minibox.vn", "ip": "10.0.0.4"}, "")
		if len(harness.mailsTo("cuong@minibox.vn")) != 2 || len(harness.mailsTo("khong-co@minibox.vn")) != 0 || verify("", "", old) != http.StatusBadRequest {
			t.Fatal("gửi lại")
		}
		harness.clock.Advance(9 * time.Minute) // 17 phút sau đăng ký, 9 phút sau gửi lại
		if verify("cuong@minibox.vn", harness.lastMatch("cuong@minibox.vn", verificationCodePattern), "") != http.StatusNoContent {
			t.Fatal("mã mới còn hạn")
		}
		harness.expect(http.StatusNoContent, http.MethodPost, "/auth/email/resend", map[string]string{"email": "cuong@minibox.vn", "ip": "10.0.0.4"}, "")
		if len(harness.mailsTo("cuong@minibox.vn")) != 2 {
			t.Fatal("đã xác minh thì không gửi nữa")
		}
	})

	t.Run("gửi lại bị giới hạn theo email (cả khi đổi IP) và theo IP; hết khoá thì gửi lại được", func(t *testing.T) {
		harness.mustRegister("dung@minibox.vn", "10.0.0.6")
		resend := func(address, ip string) (int, string) {
			status, content := harness.post("/auth/email/resend", map[string]string{"email": address, "ip": ip}, "")
			if status == http.StatusNoContent {
				return status, ""
			}
			return status, decode[problem](t, content).Code
		}
		for i := range domain.EmailThreshold {
			if status, code := resend("dung@minibox.vn", "10.1.0."+strconv.Itoa(i)); status != http.StatusNoContent {
				t.Fatal(code)
			}
		}
		if _, code := resend("dung@minibox.vn", "10.1.1.1"); code != domain.ErrEmailVerificationThrottled.Code {
			t.Fatal(code)
		}
		for i := range domain.RegisterIPThreshold {
			resend("do-"+strconv.Itoa(i)+"@minibox.vn", "10.2.2.2")
		}
		if _, code := resend("do-khac@minibox.vn", "10.2.2.2"); code != domain.ErrEmailVerificationThrottled.Code {
			t.Fatal(code)
		}
		harness.clock.Advance(2 * time.Hour)
		if status, code := resend("dung@minibox.vn", "10.1.1.1"); status != http.StatusNoContent {
			t.Fatal(code)
		}
		if mails := len(harness.mailsTo("dung@minibox.vn")); mails != 2+domain.EmailThreshold {
			t.Fatal(mails)
		}
	})
}

func TestDatLaiMatKhau(t *testing.T) {
	harness := newHarness(t)
	const newPassword = "banh-mi-pate-trung-7"
	forgot := func(address, ip string) (int, string) {
		status, content := harness.post("/auth/password/forgot", map[string]string{"email": address, "ip": ip}, "")
		if status == http.StatusNoContent {
			return status, ""
		}
		return status, decode[problem](t, content).Code
	}
	reset := func(token, newValue string) (int, string) {
		status, content := harness.post("/auth/password/reset", map[string]string{"token": token, "password": newValue}, "")
		if status == http.StatusNoContent {
			return status, ""
		}
		return status, decode[problem](t, content).Code
	}
	resetToken := func(address string) string {
		mails := harness.mailsTo(address)
		for i := len(mails) - 1; i >= 0; i-- {
			if strings.Contains(mails[i].Subject, "mật khẩu") {
				return tokenPattern.FindStringSubmatch(mails[i].Body)[1]
			}
		}
		t.Fatalf("không có email đặt lại tới %s", address)
		return ""
	}

	t.Run("ac247_5 đặt lại qua link email: mọi refresh token cũ bị thu hồi, mật khẩu mới đăng nhập được, cũ thì không", func(t *testing.T) {
		harness.mustRegister("lan@minibox.vn", "10.0.0.1")
		phone, laptop := harness.mustLogin("lan@minibox.vn"), harness.mustLogin("lan@minibox.vn")
		if status, code := forgot("Lan@Minibox.vn", "10.0.0.1"); status != http.StatusNoContent {
			t.Fatal(code)
		}
		if status, code := reset(resetToken("lan@minibox.vn"), newPassword); status != http.StatusNoContent {
			t.Fatal(code)
		}
		for _, session := range []tokenResponse{phone, laptop} {
			if status, _ := harness.refresh(session.RefreshToken); status != http.StatusUnauthorized {
				t.Fatal("phiên cũ phải bị thu hồi")
			}
		}
		if scalar[int64](harness, "SELECT count(*) FROM refresh_token WHERE revoked_at IS NULL") != 0 {
			t.Fatal("còn refresh token chưa thu hồi")
		}
		if _, _, code := harness.login("lan@minibox.vn", password, "10.9.9.9"); code != domain.ErrInvalidCredentials.Code {
			t.Fatal("mật khẩu cũ phải hết hiệu lực")
		}
		if status, _, code := harness.login("lan@minibox.vn", newPassword, "10.9.9.9"); status != http.StatusOK {
			t.Fatal(code)
		}
		if scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'PasswordResetCompleted'") != 1 {
			t.Fatal("audit")
		}
		// Link tới được email chứng minh sở hữu email: tài khoản chưa xác minh thành đã xác minh.
		if !scalar[bool](harness, "SELECT email_verified_at IS NOT NULL FROM account WHERE email = 'lan@minibox.vn'") ||
			scalar[int64](harness, "SELECT count(*) FROM email_verification") != 0 {
			t.Fatal("đặt lại phải xác minh email")
		}
	})

	t.Run("link dùng một lần, hết hạn sau 30 phút; yêu cầu mới thay link cũ", func(t *testing.T) {
		harness.mustRegister("binh@minibox.vn", "10.0.0.2")
		forgot("binh@minibox.vn", "10.0.0.2")
		old := resetToken("binh@minibox.vn")
		forgot("binh@minibox.vn", "10.0.0.2")
		current := resetToken("binh@minibox.vn")
		if _, code := reset(old, newPassword); code != domain.ErrInvalidPasswordReset.Code {
			t.Fatal(code)
		}
		harness.clock.Advance(domain.PasswordResetLifetime)
		if _, code := reset(current, newPassword); code != domain.ErrInvalidPasswordReset.Code {
			t.Fatal(code)
		}
		forgot("binh@minibox.vn", "10.0.0.2")
		fresh := resetToken("binh@minibox.vn")
		harness.clock.Advance(domain.PasswordResetLifetime - time.Second)
		if status, code := reset(fresh, newPassword); status != http.StatusNoContent {
			t.Fatal(code)
		}
		if _, code := reset(fresh, "mat-khau-khac-nua-99"); code != domain.ErrInvalidPasswordReset.Code {
			t.Fatal(code)
		}
		if scalar[int64](harness, "SELECT count(*) FROM password_reset") != 0 {
			t.Fatal("link đã dùng phải bị xoá")
		}
	})

	t.Run("mật khẩu mới yếu bị từ chối và link vẫn dùng được; token rác/quá dài trả lỗi chung", func(t *testing.T) {
		harness.mustRegister("cuong@minibox.vn", "10.0.0.3")
		forgot("cuong@minibox.vn", "10.0.0.3")
		token := resetToken("cuong@minibox.vn")
		if _, code := reset(token, "ngan"); code != domain.ErrPasswordTooShort.Code {
			t.Fatal(code)
		}
		if _, code := reset("khong-phai-token", newPassword); code != domain.ErrInvalidPasswordReset.Code {
			t.Fatal(code)
		}
		if status, _ := reset(strings.Repeat("a", 200), newPassword); status != http.StatusBadRequest {
			t.Fatal(status)
		}
		if status, code := reset(token, newPassword); status != http.StatusNoContent {
			t.Fatal(code)
		}
	})

	t.Run("email không có tài khoản: 204, không gửi; giới hạn theo email (cả khi đổi IP) và theo IP", func(t *testing.T) {
		harness.mustRegister("dung@minibox.vn", "10.0.0.4")
		if status, _ := forgot("khong-co@minibox.vn", "10.0.0.4"); status != http.StatusNoContent || len(harness.mailsTo("khong-co@minibox.vn")) != 0 {
			t.Fatal("không lộ tồn tại")
		}
		for i := range domain.EmailThreshold {
			forgot("dung@minibox.vn", "10.1.0."+strconv.Itoa(i))
		}
		if _, code := forgot("dung@minibox.vn", "10.1.1.1"); code != domain.ErrPasswordResetThrottled.Code {
			t.Fatal(code)
		}
		for i := range domain.RegisterIPThreshold {
			forgot("do-"+strconv.Itoa(i)+"@minibox.vn", "10.2.2.2")
		}
		if _, code := forgot("do-khac@minibox.vn", "10.2.2.2"); code != domain.ErrPasswordResetThrottled.Code {
			t.Fatal(code)
		}
		harness.clock.Advance(2 * time.Hour)
		if status, code := forgot("dung@minibox.vn", "10.1.1.1"); status != http.StatusNoContent {
			t.Fatal(code)
		}
	})
}

func TestTuyChonHienThi(t *testing.T) {
	harness := newHarness(t)
	customerID := harness.addAccount(domain.KindCustomer, "khach@minibox.vn", "", true, true)
	token := harness.mustLogin("khach@minibox.vn").AccessToken
	type preferences struct {
		Locale   *string `json:"locale"`
		TimeZone string  `json:"timeZone"`
	}
	read := func() preferences {
		return decode[preferences](t, harness.expect(http.StatusOK, http.MethodGet, "/me/preferences", nil, token))
	}

	t.Run("mặc định Asia/Ho_Chi_Minh, chưa chọn locale; PUT lưu, ghi audit, GET đọc lại; null = bỏ chọn", func(t *testing.T) {
		if got := read(); got.Locale != nil || got.TimeZone != domain.DefaultTimeZone {
			t.Fatalf("%+v", got)
		}
		harness.expect(http.StatusNoContent, http.MethodPut, "/me/preferences", map[string]any{"locale": "EN", "timeZone": "Europe/Berlin"}, token)
		if got := read(); got.Locale == nil || *got.Locale != "en" || got.TimeZone != "Europe/Berlin" {
			t.Fatalf("%+v", got)
		}
		if scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'AccountPreferencesChanged' AND aggregate_id = '"+customerID+"'") != 1 {
			t.Fatal("audit")
		}
		harness.expect(http.StatusNoContent, http.MethodPut, "/me/preferences", map[string]any{"locale": nil, "timeZone": "Asia/Ho_Chi_Minh"}, token)
		if got := read(); got.Locale != nil || got.TimeZone != domain.DefaultTimeZone {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("từ chối locale sai BCP 47 và múi giờ không phải IANA", func(t *testing.T) {
		for _, testCase := range [][2]string{{"vi_VN", "Asia/Ho_Chi_Minh"}, {"vi", "GMT+7"}, {"vi", "Mars/Olympus"}, {"vi", ""}, {"vi", "Local"}} {
			if status, _ := harness.send(http.MethodPut, "/me/preferences", map[string]any{"locale": testCase[0], "timeZone": testCase[1]}, token); status != http.StatusBadRequest {
				t.Errorf("%v = %d", testCase, status)
			}
		}
		if scalar[string](harness, "SELECT time_zone FROM account WHERE id = '"+customerID+"'") != domain.DefaultTimeZone {
			t.Fatal("không được ghi")
		}
	})

	t.Run("chưa đăng nhập bị 401", func(t *testing.T) {
		harness.expect(http.StatusUnauthorized, http.MethodGet, "/me/preferences", nil, "")
		harness.expect(http.StatusUnauthorized, http.MethodPut, "/me/preferences", map[string]any{"locale": "en", "timeZone": "UTC"}, "")
	})
}

func TestDatabaseVaHost(t *testing.T) {
	harness := newHarness(t)

	t.Run("migrate chạy lại không đổi gì; journal đủ script", func(t *testing.T) {
		if err := migrate.Migrate(context.Background(), harness.migrator, serviceName, database.Scripts); err != nil {
			t.Fatal(err)
		}
		if count := scalar[int64](harness, "SELECT count(*) FROM identity.schema_versions"); count < 21 {
			t.Fatalf("journal có %d script", count)
		}
	})

	t.Run("bảng Wolverine đã bị thay bằng outbox/inbox", func(t *testing.T) {
		if scalar[int64](harness, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'identity' AND table_name LIKE 'wolverine%'") != 0 {
			t.Fatal("còn bảng wolverine")
		}
	})

	t.Run("ràng buộc account: kind, email/username duy nhất và chữ thường (173.47), phải có một trong hai", func(t *testing.T) {
		const insert = "INSERT INTO account (id, kind, email, username, password_hash) VALUES (gen_random_uuid(), "
		harness.exec(insert + "'staff', 'an@minibox.vn', 'kho.an', '$argon2id$x')")
		for _, values := range []string{"'admin', 'c@minibox.vn', NULL, NULL)", "'customer', 'an@minibox.vn', NULL, NULL)",
			"'customer', NULL, 'kho.an', NULL)", "'customer', NULL, NULL, NULL)", "'customer', 'Hoa@minibox.vn', NULL, NULL)",
			"'customer', NULL, 'Kho.Binh', NULL)"} {
			if err := execute(harness.migrator, insert+values); err == nil {
				t.Errorf("phải bị chặn: %s", values)
			}
		}
		for _, sql := range []string{"UPDATE account SET locale = 'VI'", "UPDATE account SET time_zone = ''"} {
			if err := execute(harness.migrator, sql); err == nil {
				t.Errorf("phải bị chặn: %s", sql)
			}
		}
	})

	t.Run("role app không UPDATE/DELETE/TRUNCATE audit_log, không TRUNCATE bảng quyền", func(t *testing.T) {
		for _, check := range []string{"has_table_privilege('identity_app', 'audit_log', 'UPDATE')", "has_table_privilege('identity_app', 'audit_log', 'DELETE')",
			"has_table_privilege('identity_app', 'audit_log', 'TRUNCATE')", "has_table_privilege('identity_app', 'role_assignment', 'TRUNCATE')",
			"has_table_privilege('identity_app', 'role_permission', 'TRUNCATE')"} {
			if scalar[bool](harness, "SELECT "+check) {
				t.Errorf("%s phải false", check)
			}
		}
	})
}

// execute chạy sql và trả lỗi (không làm test fail) để kiểm ràng buộc DB.
func execute(connectionString, sql string) error {
	connection, err := pgx.Connect(context.Background(), connectionString)
	if err != nil {
		return err
	}
	defer connection.Close(context.Background())
	_, err = connection.Exec(context.Background(), sql)
	return err
}

// jsonText trả JSON của value (dùng cho so sánh jsonb trong SQL).
func jsonText(t *testing.T, value any) string {
	t.Helper()
	content, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
