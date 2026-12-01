package domain

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 TOTP mặc định HMAC-SHA1, mọi ứng dụng authenticator dùng; không dùng để băm lưu trữ.
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP theo RFC 6238: HMAC-SHA1, 6 chữ số, bước 30 giây — mặc định của mọi ứng dụng authenticator.
const (
	// TOTPStep là độ dài một bước thời gian.
	TOTPStep = 30 * time.Second
	// TOTPSecretLength là số byte secret sinh khi đăng ký (160 bit, khuyến nghị của RFC 4226).
	TOTPSecretLength = 20
	// RecoveryCodeCount là số mã khôi phục cấp mỗi lần bật MFA.
	RecoveryCodeCount = 10
	// MFAIssuer là tên nhà phát hành hiển thị trong ứng dụng authenticator.
	MFAIssuer = "Minibox"
)

// base32NoPadding là Base32 RFC 4648 không padding — định dạng secret trong otpauth URI và mã khôi phục.
var base32NoPadding = base32.StdEncoding.WithPadding(base32.NoPadding)

// TOTPStepAt trả số bước 30 giây kể từ Unix epoch chứa thời điểm moment.
func TOTPStepAt(moment time.Time) int64 { return moment.Unix() / int64(TOTPStep/time.Second) }

// TOTPCode tính mã 6 chữ số (giữ số 0 đầu) của bước step với secret dùng chung.
func TOTPCode(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	hash := mac.Sum(nil)
	offset := hash[len(hash)-1] & 0x0F
	value := (binary.BigEndian.Uint32(hash[offset:]) & 0x7FFFFFFF) % 1_000_000
	return fmt.Sprintf("%06d", value)
}

// MatchTOTP tìm bước có mã trùng code trong khoảng lệch ±1 bước quanh now, bỏ mọi bước ≤ lastUsedStep (chống phát lại;
// hasLastUsedStep = false nếu chưa dùng mã nào). Trả bước khớp nhỏ nhất và true; so sánh thời gian hằng.
func MatchTOTP(secret []byte, code string, now time.Time, lastUsedStep int64, hasLastUsedStep bool) (int64, bool) {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return 0, false
	}
	current := TOTPStepAt(now)
	var matched int64
	found := false
	for step := current - 1; step <= current+1; step++ {
		if hasLastUsedStep && step <= lastUsedStep {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(TOTPCode(secret, step))) == 1 && !found {
			matched, found = step, true
		}
	}
	return matched, found
}

// NewTOTPSecret sinh secret TOTP ngẫu nhiên TOTPSecretLength byte (mã hoá trước khi lưu).
func NewTOTPSecret() []byte { return randomBytes(TOTPSecretLength) }

// Base32 mã hoá data theo RFC 4648 không padding (chữ hoa A–Z, 2–7).
func Base32(data []byte) string { return base32NoPadding.EncodeToString(data) }

// OtpauthURI dựng URI otpauth://totp/... (Key Uri của Google Authenticator) để hiển thị QR cho label (email hoặc username);
// label mã hoá như EscapeDataString (@ → %40, khoảng trắng → %20).
func OtpauthURI(label, secretBase32 string) string {
	return "otpauth://totp/" + MFAIssuer + ":" + strings.ReplaceAll(url.QueryEscape(label), "+", "%20") + "?secret=" + secretBase32 + "&issuer=" + MFAIssuer +
		"&algorithm=SHA1&digits=6&period=30"
}

// NewRecoveryCode sinh mã khôi phục 80 bit dạng XXXX-XXXX-XXXX-XXXX (Base32), chỉ lộ một lần. 80 bit đủ để bản băm SHA-256
// không bị dò ngược khi lộ DB nên không cần băm chậm.
func NewRecoveryCode() string {
	raw := Base32(randomBytes(10))
	return raw[0:4] + "-" + raw[4:8] + "-" + raw[8:12] + "-" + raw[12:16]
}

// NormalizeRecoveryCode bỏ gạch nối, khoảng trắng và đổi chữ hoa; trả 16 ký tự Base32 và true, hoặc false nếu sai định dạng.
func NormalizeRecoveryCode(code string) (string, bool) {
	normalized := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	if len(normalized) != 16 || strings.Trim(normalized, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return "", false
	}
	return normalized, true
}

// HashRecoveryCode băm mã khôi phục đã chuẩn hoá để lưu (SHA-256).
func HashRecoveryCode(normalized string) []byte {
	hash := sha256.Sum256([]byte(normalized))
	return hash[:]
}

// randomBytes đọc length byte từ nguồn ngẫu nhiên mật mã; crypto/rand.Read không trả lỗi (Go ≥ 1.24, lỗi thì crash).
func randomBytes(length int) []byte {
	data := make([]byte, length)
	_, _ = rand.Read(data)
	return data
}
