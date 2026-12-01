package domain

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)

func TestValidatePassword(t *testing.T) {
	type testCase struct {
		password string
		want     error
	}
	for _, testCase := range []testCase{
		{"", ErrPasswordTooShort},
		{"Ab1!xyz", ErrPasswordTooShort},
		{"9chars!!X", ErrPasswordTooShort},
		{"1234567890", ErrPasswordTooCommon},
		{"Password123", ErrPasswordTooCommon},
		{"QWERTYUIOP", ErrPasswordTooCommon},
		{"anhyeuem123", ErrPasswordTooCommon},
		{strings.Repeat("x", PasswordMaxLength+1), ErrPasswordTooLong},
		{"tra-sua-tran-chau-42", nil},
		{"mật-khẩu-tiếng-việt", nil},
	} {
		if err := ValidatePassword(testCase.password); !errors.Is(err, testCase.want) {
			t.Errorf("ValidatePassword(%q) = %v, muốn %v", testCase.password, err, testCase.want)
		}
	}
}

func TestRegisterAccountChuanHoaVaKiemDinhDanh(t *testing.T) {
	account, err := RegisterAccount("id-1", KindStaff, " An@Minibox.VN ", " Kho.An ", "$argon2id$hash")
	if err != nil {
		t.Fatal(err)
	}
	state := account.State()
	if state.Email != "an@minibox.vn" || state.Username != "kho.an" || state.Version != 0 || state.TimeZone != DefaultTimeZone {
		t.Fatalf("state = %+v", state)
	}
	events := account.PullEvents()
	if len(events) != 1 || events[0].Action != ActionAccountRegistered {
		t.Fatalf("events = %+v", events)
	}
	if payload := events[0].Payload.(AccountEventPayload); payload.AccountID != "id-1" || payload.Kind != KindStaff {
		t.Fatalf("payload = %+v (không được mang email/username)", payload)
	}

	type testCase struct {
		email, username string
		want            error
	}
	for _, testCase := range []testCase{
		{"", " ", ErrLoginRequired},
		{"khong-co-a-cong", "", ErrInvalidEmail},
		{"An <an@minibox.vn>", "", ErrInvalidEmail},
		{"", "ab", ErrInvalidUsername},
		{"", "co khoang trang", ErrInvalidUsername},
		{"", "an@minibox.vn", ErrInvalidUsername},
		{"", "0901234567", ErrInvalidUsername},
	} {
		if _, err := RegisterAccount("id", KindCustomer, testCase.email, testCase.username, "h"); !errors.Is(err, testCase.want) {
			t.Errorf("RegisterAccount(%q, %q) = %v, muốn %v", testCase.email, testCase.username, err, testCase.want)
		}
	}
}

// RFC 6238 phụ lục B, vector SHA-1 (6 chữ số cuối).
func TestTOTPVectorRFC6238VaCuaSoLech(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unixSeconds, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924",
		2000000000: "279037", 20000000000: "353130"} {
		if got := TOTPCode(secret, TOTPStepAt(time.Unix(unixSeconds, 0))); got != want {
			t.Errorf("TOTPCode(%d) = %s, muốn %s", unixSeconds, got, want)
		}
	}
	now := time.Unix(1111111111, 0)
	step := TOTPStepAt(now)
	type testCase struct {
		name     string
		code     string
		lastUsed int64
		hasLast  bool
		want     int64
		matched  bool
	}
	for _, testCase := range []testCase{
		{"lệch -1 bước", TOTPCode(secret, step-1), 0, false, step - 1, true},
		{"lệch +1 bước", TOTPCode(secret, step+1), 0, false, step + 1, true},
		{"lệch 2 bước", TOTPCode(secret, step-2), 0, false, 0, false},
		{"sai mã", "000000", 0, false, 0, false},
		{"sai độ dài", "12345", 0, false, 0, false},
		{"bước đã dùng", TOTPCode(secret, step), step, true, 0, false},
	} {
		got, matched := MatchTOTP(secret, testCase.code, now, testCase.lastUsed, testCase.hasLast)
		if got != testCase.want || matched != testCase.matched {
			t.Errorf("%s: MatchTOTP = %d %v", testCase.name, got, matched)
		}
	}
	if got := Base32(secret); got != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" {
		t.Errorf("Base32 = %s", got)
	}
}

func Test_ac195_3_lock_escalates(t *testing.T) {
	type testCase struct {
		failures int32
		minutes  int
		locked   bool
	}
	for _, testCase := range []testCase{{4, 0, false}, {5, 1, true}, {6, 2, true}, {9, 16, true}, {10, 30, true}, {1000, 30, true}} {
		lockFor, locked := LockFor(testCase.failures, AccountThreshold)
		if locked != testCase.locked || lockFor != time.Duration(testCase.minutes)*time.Minute {
			t.Errorf("LockFor(%d) = %v %v", testCase.failures, lockFor, locked)
		}
	}
}

func TestLoginThrottleDemTrongCuaSoVaReset(t *testing.T) {
	throttle := NewLoginThrottle(IPThrottleKey("10.0.0.1"))
	for range AccountThreshold {
		throttle.RecordFailure(AccountThreshold, t0)
	}
	if !throttle.IsLocked(t0) || throttle.IsLocked(t0.Add(BaseLock)) {
		t.Fatal("phải khoá đúng BaseLock sau khi tới ngưỡng")
	}
	throttle.RecordFailure(AccountThreshold, t0.Add(ThrottleWindow+time.Second))
	if throttle.Failures() != 1 {
		t.Fatalf("quá cửa sổ phải đếm lại từ 1, được %d", throttle.Failures())
	}
	throttle.Reset()
	if throttle.Failures() != 0 || !throttle.LockedUntil().IsZero() {
		t.Fatal("Reset phải xoá bộ đếm và khoá")
	}
	if strings.Contains(AccountThrottleKey("an@minibox.vn"), "minibox") {
		t.Fatal("khoá theo định danh phải là SHA-256, không chứa định danh thô")
	}
}

func TestNormalizeIP(t *testing.T) {
	type testCase struct {
		input string
		want  string
		ok    bool
	}
	for _, testCase := range []testCase{
		{"10.0.0.1", "10.0.0.1", true},
		{" ::ffff:10.0.0.1 ", "10.0.0.1", true},
		{"2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64", true},
		{"2001:db8:1:2::9", "2001:db8:1:2::/64", true},
		{"", "", false},
		{"không phải ip", "", false},
		{"10.0.0.1/24", "", false},
	} {
		got, ok := NormalizeIP(testCase.input)
		if got != testCase.want || ok != testCase.ok {
			t.Errorf("NormalizeIP(%q) = %q %v", testCase.input, got, ok)
		}
	}
}

func TestRefreshTokenXoayVaDungLai(t *testing.T) {
	first, value := OpenSession("family-1", "account-1", KindStaff, []string{"pwd"}, t0)
	if !bytes.Equal(first.State().Hash, HashRefreshToken(value)) || !first.ExpiresAt().Equal(t0.Add(30*time.Minute)) {
		t.Fatalf("token đầu = %+v", first.State())
	}
	next, nextValue, err := first.Rotate(KindStaff, t0.Add(10*time.Minute))
	if err != nil || nextValue == value || next.FamilyID() != "family-1" || !next.AuthTime().Equal(t0) || !slices.Equal(next.AuthMethods(), []string{"pwd"}) {
		t.Fatalf("xoay: %v %+v", err, next.State())
	}
	// Token đã xoay bị đưa lại sau khi hết hạn vẫn là dùng lại (thu hồi cả phiên), finding 173.54.
	if _, _, err := first.Rotate(KindStaff, t0.Add(2*time.Hour)); !errors.Is(err, ErrRefreshTokenReused) {
		t.Fatalf("dùng lại = %v", err)
	}
	if _, _, err := next.Rotate(KindStaff, t0.Add(2*time.Hour)); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("hết hạn = %v", err)
	}
}

func TestRefreshTokenThoiHanPhien(t *testing.T) {
	token, _ := OpenSession("f", "a", KindStaff, []string{"pwd"}, t0)
	for i := 1; i <= 16; i++ { // 16 × 29 phút = 7 giờ 44 phút
		next, _, err := token.Rotate(KindStaff, t0.Add(time.Duration(29*i)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		token = next
	}
	if !token.ExpiresAt().Equal(t0.Add(8 * time.Hour)) {
		t.Fatalf("phiên nhân viên không vượt 8 giờ: %v", token.ExpiresAt())
	}
	customer, _ := OpenSession("f", "a", KindCustomer, []string{"pwd"}, t0)
	if !customer.ExpiresAt().Equal(t0.Add(30 * 24 * time.Hour)) {
		t.Fatalf("khách trượt 30 ngày: %v", customer.ExpiresAt())
	}
	if ValidRefreshTokenInput("") || ValidRefreshTokenInput(strings.Repeat("a", RefreshTokenMaxLength+1)) {
		t.Fatal("token rỗng hoặc quá dài phải bị từ chối trước khi băm")
	}
}

func TestChinhSachPhanCong(t *testing.T) {
	required := RequiredAssignmentPermissions([]string{"inventory.adjustment.create", "inventory.adjustment.create"})
	if !slices.Equal(required, []string{AssignmentManagePermission, "inventory.adjustment.create"}) {
		t.Fatalf("required = %v", required)
	}
	all := func(string) bool { return true }
	onlyManage := func(permission string) bool { return permission == AssignmentManagePermission }
	if err := CanChangeAssignment("actor", "target", required, all); err != nil {
		t.Fatal(err)
	}
	if err := CanChangeAssignment("actor", "target", required, onlyManage); !errors.Is(err, ErrAssignmentForbidden) {
		t.Fatalf("thiếu quyền của vai trò = %v", err)
	}
	if err := CanChangeAssignment("actor", "actor", required, all); !errors.Is(err, ErrAssignmentForbidden) {
		t.Fatalf("tự đổi phân công = %v", err)
	}
	for scope, valid := range map[string]bool{"*": true, "wh:1": true, "farm:30": true, "wh:0": false, "wh:1\n": false, "kho:1": false, "": false} {
		if IsValidScope(scope) != valid {
			t.Errorf("IsValidScope(%q) != %v", scope, valid)
		}
	}
}

func TestGrantRevokeGhiAnhChupVaThayDoi(t *testing.T) {
	account := RestoreAccount(AccountState{ID: "target", Kind: KindStaff, Assignments: []Assignment{{RoleID: "r-qc", Scope: "*"}}})
	warehouse := RestoreRole("r-wh", "warehouse", KindStaff, nil)
	codes := map[string]string{"r-qc": "qc", "r-wh": "warehouse"}
	granted, err := account.Grant(warehouse, "wh:2", "actor", codes)
	if err != nil || !granted {
		t.Fatal(granted, err)
	}
	if again, _ := account.Grant(warehouse, "wh:2", "actor", codes); again {
		t.Fatal("gán trùng phải là false")
	}
	if _, err := account.Grant(RestoreRole("r-c", "buyer", KindCustomer, nil), "*", "actor", codes); !errors.Is(err, ErrAssignmentKindMismatch) {
		t.Fatalf("sai loại = %v", err)
	}
	if err := account.Revoke(RestoreRole("r-qc", "qc", KindStaff, nil), "*", codes); err != nil {
		t.Fatal(err)
	}
	if err := account.Revoke(warehouse, "wh:9", codes); !errors.Is(err, ErrAssignmentNotFound) {
		t.Fatalf("không có phân công = %v", err)
	}
	added, removed := account.AssignmentChanges()
	if len(added) != 1 || added[0].GrantedBy != "actor" || len(removed) != 1 || removed[0].RoleID != "r-qc" {
		t.Fatalf("thay đổi = %+v %+v", added, removed)
	}
	events := account.PullEvents()
	granted0 := events[0].Payload.(AssignmentChangedPayload)
	if len(events) != 2 || !slices.Equal(granted0.Before, []AssignmentItem{{"qc", "*"}}) ||
		!slices.Equal(granted0.After, []AssignmentItem{{"qc", "*"}, {"warehouse", "wh:2"}}) {
		t.Fatalf("ảnh chụp = %+v", events)
	}
}

func TestMFAKhoiPhucDungMotLanVaChongPhatLai(t *testing.T) {
	account, _ := RegisterAccount("id", KindStaff, "an@minibox.vn", "", "")
	secret := NewTOTPSecret()
	if err := account.VerifyMFA(secret, "123456", t0); !errors.Is(err, ErrMFANotEnrolled) {
		t.Fatal(err)
	}
	if err := account.BeginMFAEnrollment([]byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	codes, err := account.ConfirmMFA(secret, TOTPCode(secret, TOTPStepAt(t0)), t0)
	if err != nil || len(codes) != RecoveryCodeCount || !account.HasMFA() {
		t.Fatal(codes, err)
	}
	if distinct := slices.Compact(slices.Sorted(slices.Values(codes))); len(distinct) != RecoveryCodeCount {
		t.Fatal("mã khôi phục phải khác nhau")
	}
	for _, recovery := range account.State().RecoveryCodes {
		for _, code := range codes {
			if bytes.Contains(recovery.Hash, []byte(code)) {
				t.Fatal("chỉ lưu bản băm mã khôi phục")
			}
		}
	}
	if err := account.BeginMFAEnrollment([]byte{4}); !errors.Is(err, ErrMFAAlreadyEnrolled) {
		t.Fatal(err)
	}
	if err := account.VerifyMFA(secret, TOTPCode(secret, TOTPStepAt(t0)), t0); !errors.Is(err, ErrInvalidMFACode) {
		t.Fatalf("bước đã dùng = %v", err)
	}
	later := t0.Add(TOTPStep)
	if err := account.VerifyMFA(secret, TOTPCode(secret, TOTPStepAt(later)), later); err != nil {
		t.Fatal(err)
	}
	if err := account.VerifyMFA(secret, strings.ToLower(codes[0]), later); err != nil {
		t.Fatalf("mã khôi phục chữ thường = %v", err)
	}
	if err := account.VerifyMFA(secret, codes[0], later); !errors.Is(err, ErrInvalidMFACode) {
		t.Fatalf("mã khôi phục dùng lại = %v", err)
	}
	if err := account.DisableMFA(); !errors.Is(err, ErrMFARequiredForStaff) {
		t.Fatalf("nhân viên tắt MFA = %v", err)
	}
}

func TestXacMinhEmailHuySauNamLanSai(t *testing.T) {
	account, _ := RegisterAccount("0190-aa", KindCustomer, "an@minibox.vn", "", "h")
	secret, err := account.IssueEmailVerification(t0)
	if err != nil || len(secret.Code) != 6 {
		t.Fatal(secret, err)
	}
	if err := account.VerifyEmail(secret.Code, "", t0.Add(EmailVerificationLifetime)); !errors.Is(err, ErrInvalidEmailVerification) {
		t.Fatalf("hết hạn = %v", err)
	}
	wrong := "000000"
	if secret.Code == wrong {
		wrong = "111111"
	}
	for range MaxFailedAttempts {
		_ = account.VerifyEmail(wrong, "", t0)
	}
	if err := account.VerifyEmail(secret.Code, "", t0); !errors.Is(err, ErrInvalidEmailVerification) {
		t.Fatalf("sau %d lần sai mã phải bị huỷ: %v", MaxFailedAttempts, err)
	}
	secret, _ = account.IssueEmailVerification(t0)
	if err := account.VerifyEmail("", secret.Token, t0); err != nil || !account.EmailVerified() {
		t.Fatalf("xác minh bằng link = %v", err)
	}
	if _, err := account.IssueEmailVerification(t0); !errors.Is(err, ErrEmailVerificationUnavailable) {
		t.Fatalf("đã xác minh = %v", err)
	}
}

func TestChangePreferences(t *testing.T) {
	known := func(zone string) bool { return zone == "Europe/Berlin" || zone == DefaultTimeZone }
	account := RestoreAccount(AccountState{ID: "a", TimeZone: DefaultTimeZone})
	if err := account.ChangePreferences(" EN-US ", "Europe/Berlin", known); err != nil {
		t.Fatal(err)
	}
	if state := account.State(); state.Locale != "en-US" || state.TimeZone != "Europe/Berlin" || len(account.PullEvents()) != 1 {
		t.Fatalf("state = %+v", state)
	}
	if err := account.ChangePreferences("en-US", "Europe/Berlin", known); err != nil || len(account.PullEvents()) != 0 {
		t.Fatal("không đổi gì thì không ghi event")
	}
	type testCase struct{ locale, zone string }
	for _, testCase := range []testCase{{"x", "Europe/Berlin"}, {strings.Repeat("a", 36), "Europe/Berlin"}} {
		if err := account.ChangePreferences(testCase.locale, testCase.zone, known); !errors.Is(err, ErrInvalidLocale) {
			t.Errorf("%+v = %v", testCase, err)
		}
	}
	for _, zone := range []string{"", "Local", "GMT+7", "SE Asia Standard Time", "Mars/Olympus"} {
		if err := account.ChangePreferences("vi", zone, known); !errors.Is(err, ErrInvalidTimeZone) {
			t.Errorf("zone %q = %v", zone, err)
		}
	}
}

func TestLienKetXaHoiKhongChiemTruoc(t *testing.T) {
	// Tài khoản chưa xác minh có mật khẩu do người khác đặt trước: liên kết bằng mã email xoá mật khẩu đó và xác minh email.
	account, _ := RegisterAccount("0190-bb", KindCustomer, "an@minibox.vn", "", "$argon2id$cua-ke-khac")
	token, err := account.RequestExternalLink("google", "sub-1", t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := account.ConfirmExternalLink(token, t0); !errors.Is(err, ErrInvalidSocialLink) {
		t.Fatalf("đăng nhập lại tài khoản chưa xác minh không chứng minh sở hữu email: %v", err)
	}
	code, err := account.IssueExternalLinkCode(token, t0)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := account.ConfirmExternalLinkByCode(token, code, t0)
	if err != nil || provider != "google" || account.PasswordHash() != "" || !account.EmailVerified() {
		t.Fatalf("liên kết = %q %v %+v", provider, err, account.State())
	}
	added, _ := account.ExternalLoginChanges()
	if len(added) != 1 || added[0] != (ExternalLogin{"google", "sub-1"}) {
		t.Fatalf("added = %+v", added)
	}
	if err := account.UnlinkExternal("google"); !errors.Is(err, ErrLastLoginMethod) {
		t.Fatalf("gỡ cách đăng nhập cuối = %v", err)
	}
	if err := account.UnlinkExternal("facebook"); !errors.Is(err, ErrExternalLoginNotFound) {
		t.Fatalf("gỡ provider chưa liên kết = %v", err)
	}
}

func TestXacMinhQuaEmailXoaMFACuaNguoiDangKyTruoc(t *testing.T) {
	// Kẻ khác đăng ký trước bằng email nạn nhân và bật MFA: chủ email chứng minh sở hữu (đặt lại mật khẩu hoặc mã liên kết) thì
	// MFA, mã khôi phục và yêu cầu liên kết của người kia phải mất, nếu không chủ email bị khoá ngoài còn kẻ kia giữ mã khôi phục.
	preClaimed := func() *Account {
		return RestoreAccount(AccountState{ID: "d", Kind: KindCustomer, Email: "an@minibox.vn", PasswordHash: "$argon2id$cua-ke-khac",
			MFA: &MFA{SecretEncrypted: []byte("s"), ConfirmedAt: t0}, RecoveryCodes: []RecoveryCode{{Hash: []byte("h")}}})
	}
	assertCleared := func(t *testing.T, account *Account) {
		t.Helper()
		state := account.State()
		if !account.EmailVerified() || account.HasMFA() || state.MFA != nil || len(state.RecoveryCodes) != 0 || state.ExternalLinkRequest != nil {
			t.Fatalf("state = %+v", state)
		}
	}
	t.Run("đặt lại mật khẩu", func(t *testing.T) {
		account := preClaimed()
		if _, err := account.RequestExternalLink("google", "sub-ke-khac", t0); err != nil {
			t.Fatal(err)
		}
		secret, _ := account.IssuePasswordReset(t0)
		if err := account.ResetPassword(secret.Token, "$argon2id$moi", t0); err != nil {
			t.Fatal(err)
		}
		assertCleared(t, account)
	})
	t.Run("liên kết bằng mã email", func(t *testing.T) {
		account := preClaimed()
		token, _ := account.RequestExternalLink("google", "sub-1", t0)
		code, _ := account.IssueExternalLinkCode(token, t0)
		if _, err := account.ConfirmExternalLinkByCode(token, code, t0); err != nil {
			t.Fatal(err)
		}
		assertCleared(t, account)
	})
	t.Run("tài khoản đã xác minh giữ MFA", func(t *testing.T) {
		state := preClaimed().State()
		state.EmailVerifiedAt = t0
		account := RestoreAccount(state)
		secret, _ := account.IssuePasswordReset(t0)
		if err := account.ResetPassword(secret.Token, "$argon2id$moi", t0); err != nil || !account.HasMFA() {
			t.Fatalf("err = %v, MFA = %v", err, account.HasMFA())
		}
	})
}

func TestMaLienKetGioiHanGuiVaSai(t *testing.T) {
	account := RestoreAccount(AccountState{ID: "c", Kind: KindCustomer, Email: "c@minibox.vn", EmailVerifiedAt: t0})
	token, _ := account.RequestExternalLink("facebook", "sub", t0)
	for range MaxLinkCodesSent {
		if _, err := account.IssueExternalLinkCode(token, t0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := account.IssueExternalLinkCode(token, t0); !errors.Is(err, ErrSocialLinkCodeThrottled) {
		t.Fatalf("gửi quá số lần = %v", err)
	}
	for range MaxFailedAttempts {
		_, _ = account.ConfirmExternalLinkByCode(token, "x", t0)
	}
	if account.ExternalLinkProvider() != "" {
		t.Fatal("sai mã đủ số lần phải huỷ yêu cầu")
	}
}
