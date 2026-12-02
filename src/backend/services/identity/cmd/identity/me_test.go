package main

import (
	"net/http"
	"strings"
	"testing"

	"minibox/services/identity/internal/domain"
)

type profileResponse struct {
	Kind          string  `json:"kind"`
	Email         *string `json:"email"`
	EmailVerified bool    `json:"emailVerified"`
	FullName      *string `json:"fullName"`
	Phone         *string `json:"phone"`
}

type addressResponse struct {
	ID            string `json:"id"`
	RecipientName string `json:"recipientName"`
	Phone         string `json:"phone"`
	Line          string `json:"line"`
	Ward          string `json:"ward"`
	Province      string `json:"province"`
	IsDefault     bool   `json:"isDefault"`
}

func address(recipientName string, isDefault bool) map[string]any {
	return map[string]any{"recipientName": recipientName, "phone": "0901 234 567", "line": "12 Nguyễn Huệ", "ward": "Phường Sài Gòn",
		"province": "TP. Hồ Chí Minh", "isDefault": isDefault}
}

func Test_ac249_1_customer_edits_own_profile_and_addresses_only(t *testing.T) {
	harness := newHarness(t)
	customerID := harness.addAccount(domain.KindCustomer, "khach@minibox.vn", "", true, true)
	harness.addAccount(domain.KindCustomer, "khac@minibox.vn", "", true, true)
	token := harness.mustLogin("khach@minibox.vn").AccessToken
	otherToken := harness.mustLogin("khac@minibox.vn").AccessToken
	readAddresses := func(bearer string) []addressResponse {
		return decode[[]addressResponse](t, harness.expect(http.StatusOK, http.MethodGet, "/me/addresses", nil, bearer))
	}

	t.Run("hồ sơ: GET đọc của mình, PUT lưu họ tên + số điện thoại chuẩn hoá, ghi audit", func(t *testing.T) {
		profile := decode[profileResponse](t, harness.expect(http.StatusOK, http.MethodGet, "/me/profile", nil, token))
		if profile.Kind != "customer" || profile.Email == nil || *profile.Email != "khach@minibox.vn" || !profile.EmailVerified ||
			profile.FullName != nil || profile.Phone != nil {
			t.Fatalf("%+v", profile)
		}
		harness.expect(http.StatusNoContent, http.MethodPut, "/me/profile", map[string]any{"fullName": "  Nguyễn Văn A ", "phone": "+84 901.234-567"}, token)
		profile = decode[profileResponse](t, harness.expect(http.StatusOK, http.MethodGet, "/me/profile", nil, token))
		if profile.FullName == nil || *profile.FullName != "Nguyễn Văn A" || profile.Phone == nil || *profile.Phone != "+84901234567" {
			t.Fatalf("%+v", profile)
		}
		if scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'AccountProfileChanged' AND aggregate_id = '"+customerID+"'") != 1 {
			t.Fatal("audit")
		}
		other := decode[profileResponse](t, harness.expect(http.StatusOK, http.MethodGet, "/me/profile", nil, otherToken))
		if *other.Email != "khac@minibox.vn" || other.FullName != nil {
			t.Fatalf("thấy hồ sơ người khác: %+v", other)
		}
		harness.expect(http.StatusNoContent, http.MethodPut, "/me/profile", map[string]any{"fullName": nil, "phone": nil}, token)
		if profile = decode[profileResponse](t, harness.expect(http.StatusOK, http.MethodGet, "/me/profile", nil, token)); profile.FullName != nil || profile.Phone != nil {
			t.Fatalf("null = xoá: %+v", profile)
		}
	})

	t.Run("hồ sơ: từ chối họ tên/số điện thoại sai", func(t *testing.T) {
		for _, body := range []map[string]any{{"fullName": "Nguyễn\x00A", "phone": nil}, {"fullName": strings.Repeat("a", domain.FullNameMaxLength+1), "phone": nil},
			{"fullName": nil, "phone": "abc"}, {"fullName": nil, "phone": "12"}} {
			if status, _ := harness.send(http.MethodPut, "/me/profile", body, token); status != http.StatusBadRequest {
				t.Errorf("%v = %d", body, status)
			}
		}
	})

	t.Run("sổ địa chỉ: địa chỉ đầu tiên là mặc định, đặt mặc định mới bỏ mặc định cũ, sửa/xoá", func(t *testing.T) {
		first := decode[addressResponse](t, harness.expect(http.StatusCreated, http.MethodPost, "/me/addresses", address("Nhà", false), token))
		if !first.IsDefault || first.Phone != "0901234567" {
			t.Fatalf("%+v", first)
		}
		second := decode[addressResponse](t, harness.expect(http.StatusCreated, http.MethodPost, "/me/addresses", address("Công ty", true), token))
		addresses := readAddresses(token)
		if len(addresses) != 2 || addresses[0].ID != second.ID || !addresses[0].IsDefault || addresses[1].IsDefault {
			t.Fatalf("%+v", addresses)
		}
		changed := address("Nhà mới", true)
		harness.expect(http.StatusNoContent, http.MethodPut, "/me/addresses/"+first.ID, changed, token)
		addresses = readAddresses(token)
		if addresses[0].ID != first.ID || addresses[0].RecipientName != "Nhà mới" || !addresses[0].IsDefault || addresses[1].IsDefault {
			t.Fatalf("%+v", addresses)
		}
		harness.expect(http.StatusNoContent, http.MethodDelete, "/me/addresses/"+second.ID, nil, token)
		if addresses = readAddresses(token); len(addresses) != 1 {
			t.Fatalf("%+v", addresses)
		}
		if scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE aggregate_type = 'Address' AND action IN ('AddressAdded', 'AddressChanged', 'AddressRemoved')") != 4 {
			t.Fatal("audit")
		}
	})

	t.Run("sổ địa chỉ: chỉ thấy của mình, ID người khác (hoặc không có) trả 404 và không đổi gì", func(t *testing.T) {
		mine := readAddresses(token)[0]
		if len(readAddresses(otherToken)) != 0 {
			t.Fatal("thấy địa chỉ người khác")
		}
		harness.expect(http.StatusNotFound, http.MethodPut, "/me/addresses/"+mine.ID, address("Chiếm", true), otherToken)
		harness.expect(http.StatusNotFound, http.MethodDelete, "/me/addresses/"+mine.ID, nil, otherToken)
		harness.expect(http.StatusNotFound, http.MethodDelete, "/me/addresses/0190c6a0-0000-7000-8000-000000000000", nil, token)
		if got := readAddresses(token); len(got) != 1 || got[0] != mine {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("sổ địa chỉ: thiếu trường trả 400, quá 20 địa chỉ trả 409", func(t *testing.T) {
		invalid := address("", false)
		harness.expect(http.StatusBadRequest, http.MethodPost, "/me/addresses", invalid, otherToken)
		for range domain.MaxAddressesPerAccount {
			harness.expect(http.StatusCreated, http.MethodPost, "/me/addresses", address("Kho", false), otherToken)
		}
		harness.expect(http.StatusConflict, http.MethodPost, "/me/addresses", address("Thừa", false), otherToken)
	})

	t.Run("chưa đăng nhập bị 401", func(t *testing.T) {
		harness.expect(http.StatusUnauthorized, http.MethodGet, "/me/profile", nil, "")
		harness.expect(http.StatusUnauthorized, http.MethodGet, "/me/addresses", nil, "")
		harness.expect(http.StatusUnauthorized, http.MethodPost, "/me/addresses", address("Nhà", false), "")
	})
}

func Test_ac249_2_change_password_requires_current_and_revokes_other_sessions(t *testing.T) {
	harness := newHarness(t)
	customerID := harness.addAccount(domain.KindCustomer, "khach@minibox.vn", "", true, true)
	current := harness.mustLogin("khach@minibox.vn")
	other := harness.mustLogin("khach@minibox.vn")
	const newPassword = "banh-mi-op-la-2026"
	change := func(currentPassword string) (int, string) {
		status, content := harness.post("/auth/password/change", map[string]string{"currentPassword": currentPassword, "newPassword": newPassword,
			"refreshToken": current.RefreshToken}, current.AccessToken)
		if status == http.StatusNoContent {
			return status, ""
		}
		return status, decode[problem](t, content).Code
	}

	t.Run("sai mật khẩu hiện tại bị từ chối, mật khẩu cũ vẫn dùng được, phiên khác còn", func(t *testing.T) {
		if status, code := change("sai-mat-khau-hien-tai"); status != http.StatusBadRequest || code != "Identity.InvalidCurrentPassword" {
			t.Fatalf("%d %s", status, code)
		}
		if status, _ := harness.refresh(other.RefreshToken); status != http.StatusOK {
			t.Fatalf("phiên khác bị thu hồi: %d", status)
		}
	})

	t.Run("mật khẩu mới yếu bị từ chối", func(t *testing.T) {
		status, content := harness.post("/auth/password/change", map[string]string{"currentPassword": password, "newPassword": "ngan",
			"refreshToken": current.RefreshToken}, current.AccessToken)
		if status != http.StatusBadRequest || decode[problem](t, content).Code != "Identity.PasswordTooShort" {
			t.Fatalf("%d %s", status, content)
		}
	})

	t.Run("đúng mật khẩu hiện tại: đổi, thu hồi phiên khác, giữ phiên hiện tại, ghi audit", func(t *testing.T) {
		other = harness.mustLogin("khach@minibox.vn")
		if status, code := change(password); status != http.StatusNoContent {
			t.Fatalf("%d %s", status, code)
		}
		if status, _ := harness.refresh(other.RefreshToken); status != http.StatusUnauthorized {
			t.Fatalf("phiên khác còn sống: %d", status)
		}
		if status, _ := harness.refresh(current.RefreshToken); status != http.StatusOK {
			t.Fatalf("phiên hiện tại bị thu hồi: %d", status)
		}
		if status, _, _ := harness.login("khach@minibox.vn", password, "10.0.0.2"); status == http.StatusOK {
			t.Fatal("mật khẩu cũ vẫn đăng nhập được")
		}
		if status, _, code := harness.login("khach@minibox.vn", newPassword, "10.0.0.2"); status != http.StatusOK {
			t.Fatalf("mật khẩu mới: %d %s", status, code)
		}
		if scalar[int64](harness, "SELECT count(*) FROM audit_log WHERE action = 'PasswordChanged' AND aggregate_id = '"+customerID+"'") != 1 {
			t.Fatal("audit")
		}
	})

	t.Run("refresh token không thuộc người gọi bị từ chối", func(t *testing.T) {
		harness.addAccount(domain.KindCustomer, "khac@minibox.vn", "", true, true)
		stranger := harness.mustLogin("khac@minibox.vn")
		_, session, _ := harness.login("khach@minibox.vn", newPassword, "10.0.0.2")
		status, _ := harness.post("/auth/password/change", map[string]string{"currentPassword": newPassword, "newPassword": "banh-cuon-nong-2027",
			"refreshToken": stranger.RefreshToken}, session.AccessToken)
		if status != http.StatusUnauthorized {
			t.Fatalf("%d", status)
		}
	})

	t.Run("sai liên tiếp bị khoá tạm", func(t *testing.T) {
		harness.addAccount(domain.KindCustomer, "doan@minibox.vn", "", true, true)
		session := harness.mustLogin("doan@minibox.vn")
		var code string
		for range domain.AccountThreshold + 1 {
			_, content := harness.post("/auth/password/change", map[string]string{"currentPassword": "doan-mo-mat-khau", "newPassword": newPassword,
				"refreshToken": session.RefreshToken}, session.AccessToken)
			code = decode[problem](t, content).Code
		}
		if code != "Identity.LoginThrottled" {
			t.Fatalf("%s", code)
		}
	})

	t.Run("chưa đăng nhập bị 401", func(t *testing.T) {
		harness.expect(http.StatusUnauthorized, http.MethodPost, "/auth/password/change",
			map[string]string{"currentPassword": password, "newPassword": newPassword, "refreshToken": current.RefreshToken}, "")
	})
}
