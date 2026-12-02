package security

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"

	"minibox/pkg/authn"
	"minibox/services/identity/internal/app"
)

func Test_ac195_1_hash_is_argon2id_with_owasp_minimum(t *testing.T) {
	hasher := Argon2idHasher{}
	const password = "tra-sua-tran-chau-42"
	hash, err := hasher.Hash(password)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") || strings.Contains(hash, password) {
		t.Fatalf("hash = %s", hash)
	}
	other, _ := hasher.Hash(password)
	if other == hash {
		t.Fatal("mỗi lần băm phải khác salt")
	}
	if hasher.Verify(hash, password) != app.PasswordMatched {
		t.Fatal("đúng mật khẩu phải khớp")
	}
	if hasher.Verify(hash, "tra-sua-tran-chau-43") != app.PasswordFailed {
		t.Fatal("sai mật khẩu phải Failed")
	}
}

func TestArgon2idThamSoCuVaBanBamHong(t *testing.T) {
	hasher := Argon2idHasher{}
	const password = "tra-sua-tran-chau-42"
	salt := []byte("0123456789abcdef")
	old := "$argon2id$v=19$m=8192,t=1,p=1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(argon2.IDKey([]byte(password), salt, 1, 8192, 1, 32))
	if hasher.Verify(old, password) != app.PasswordRehashNeeded {
		t.Fatal("bản băm tham số cũ phải đúng nhưng cần băm lại")
	}
	for _, malformed := range []string{"khong-phai-hash", "$argon2i$v=19$m=19456,t=2,p=1$abc$def",
		"$argon2id$v=19$m=99999999,t=2,p=1$MDEyMzQ1Njc4OWFiY2RlZg$MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY"} {
		if hasher.Verify(malformed, password) != app.PasswordFailed {
			t.Errorf("bản băm hỏng %q phải Failed, không panic", malformed)
		}
	}
}

// Mật khẩu chuẩn hoá NFKC: "é" dựng sẵn và "e" + dấu tổ hợp là cùng mật khẩu (finding 173.46); bản băm cũ của dạng tổ hợp (trước
// khi chuẩn hoá) vẫn đăng nhập được và được báo băm lại.
func TestMatKhauChuanHoaNFKC(t *testing.T) {
	hasher := Argon2idHasher{}
	precomposed, combining := "cà-phê-sữa-đá", "cà-phê-sữa-đá"
	hash, _ := hasher.Hash(precomposed)
	if hasher.Verify(hash, combining) != app.PasswordMatched {
		t.Fatal("dạng tổ hợp phải khớp bản băm của dạng dựng sẵn")
	}
	salt := []byte("0123456789abcdef")
	legacy := currentPrefix + base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(argon2.IDKey([]byte(combining), salt, argon2Iterations, argon2Memory, argon2Parallelism, argon2KeyLength))
	if hasher.Verify(legacy, combining) != app.PasswordRehashNeeded {
		t.Fatal("bản băm trước khi chuẩn hoá phải khớp và cần băm lại")
	}
}

func Test_ac200_4_secret_encrypted(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	protector, err := NewAESGCMProtector(key)
	if err != nil {
		t.Fatal(err)
	}
	const accountID = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	secret := []byte("12345678901234567890")
	encrypted, err := protector.Protect(accountID, secret)
	if err != nil || bytes.Contains(encrypted, secret) || len(encrypted) != nonceSize+tagSize+len(secret) {
		t.Fatalf("encrypted = %x, %v", encrypted, err)
	}
	decrypted, err := protector.Unprotect(accountID, encrypted)
	if err != nil || !bytes.Equal(decrypted, secret) {
		t.Fatalf("giải mã = %q, %v", decrypted, err)
	}
	tampered := bytes.Clone(encrypted)
	tampered[len(tampered)-1] ^= 1
	for name, input := range map[string][]byte{"bị sửa": tampered, "quá ngắn": encrypted[:20], "rỗng": nil} {
		if _, err := protector.Unprotect(accountID, input); !errors.Is(err, ErrCiphertextInvalid) {
			t.Errorf("%s: %v (phải ErrCiphertextInvalid, không panic)", name, err)
		}
	}
	if _, err := protector.Unprotect("0190a1b2-c3d4-7e5f-8a9b-000000000000", encrypted); !errors.Is(err, ErrCiphertextInvalid) {
		t.Fatal("ciphertext chép sang tài khoản khác phải không giải mã được")
	}
	if _, err := NewAESGCMProtector(key[:16]); err == nil {
		t.Fatal("khoá không dài 32 byte phải lỗi")
	}
}

// AAD theo thứ tự Guid.ToByteArray của .NET để giải mã secret bản .NET đã lưu.
func TestAssociatedDataTheoThuTuByteGuidCu(t *testing.T) {
	additionalData, err := associatedData("00112233-4455-6677-8899-aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(additionalData); got != "33221100554477668899aabbccddeeff" {
		t.Fatalf("AAD = %s", got)
	}
}

func Test_ac195_4_token_expires_after_5_minutes_with_claims(t *testing.T) {
	now := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	ring := NewKeyRing("http://identity:8080/", DefaultKeyPeriod, func() time.Time { return now })
	token, expiresAt, err := ring.Issue(app.AccessTokenClaims{Subject: "acc-1", Kind: "staff",
		Permissions:     map[string][]string{"*": {"catalog.product.read"}, "wh:2": {"inventory.adjustment.approve"}},
		AuthenticatedAt: now.Add(-time.Minute), AuthenticationMethods: []string{"pwd", "mfa"}})
	if err != nil || !expiresAt.Equal(now.Add(5*time.Minute)) {
		t.Fatal(expiresAt, err)
	}
	parts := strings.Split(token, ".")
	var header struct{ Alg, Kid string }
	var claims struct {
		Iss, Sub, Kind, Jti string
		Aud                 []string
		AuthTime            int64 `json:"auth_time"`
		Amr                 []string
		Perms               map[string][]string
	}
	decode := func(part string, target any) {
		content, err := base64.RawURLEncoding.DecodeString(part)
		if err != nil || json.Unmarshal(content, target) != nil {
			t.Fatalf("giải mã %s: %v", part, err)
		}
	}
	decode(parts[0], &header)
	decode(parts[1], &claims)
	var timestamps struct{ Iat, Exp int64 }
	decode(parts[1], &timestamps)
	currentKeyID, _ := ring.CurrentKeyID()
	if header.Alg != "ES256" || header.Kid != currentKeyID || timestamps.Exp-timestamps.Iat != 300 || claims.Sub != "acc-1" ||
		claims.Kind != "staff" || claims.AuthTime != now.Add(-time.Minute).Unix() || claims.Iss != "http://identity:8080" ||
		len(claims.Aud) != 1 || claims.Aud[0] != authn.Audience || claims.Perms["wh:2"][0] != "inventory.adjustment.approve" ||
		len(claims.Amr) != 2 || claims.Jti == "" {
		t.Fatalf("header %+v claims %+v", header, claims)
	}
	other, _, _ := ring.Issue(app.AccessTokenClaims{Subject: "acc-1", Kind: "staff", AuthenticatedAt: now})
	var otherClaims struct{ Jti string }
	decode(strings.Split(other, ".")[1], &otherClaims)
	if otherClaims.Jti == claims.Jti {
		t.Fatal("jti phải khác nhau")
	}
}

func TestXoayKhoaCongBoTruocVaGiuKhoaCu(t *testing.T) {
	now := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	ring := NewKeyRing("http://identity:8080", DefaultKeyPeriod, func() time.Time { return now })
	first, _ := ring.CurrentKeyID()
	published := ring.PublishedKeys()
	if len(published) != 2 {
		t.Fatalf("công bố %d khoá, muốn 2 (hiện tại + kế tiếp)", len(published))
	}
	next := published[0].KeyID
	if next == first {
		next = published[1].KeyID
	}
	now = now.Add(DefaultKeyPeriod)
	if current, _ := ring.CurrentKeyID(); current != next {
		t.Fatal("khoá kế tiếp phải là khoá được công bố từ trước")
	}
	if _, err := ring.PublicKey(context.Background(), first); err != nil {
		t.Fatal("token ký trước lúc xoay phải còn kiểm được")
	}
	now = now.Add(DefaultKeyPeriod)
	if _, err := ring.PublicKey(context.Background(), first); err == nil || len(ring.PublishedKeys()) != 3 {
		t.Fatal("khoá cũ hơn một chu kỳ phải bị gỡ, JWKS còn trước + hiện tại + kế tiếp")
	}
	content, _ := json.Marshal(ring.PublishedKeys())
	if strings.Contains(strings.ToLower(string(content)), `"d"`) {
		t.Fatal("JWKS chỉ có phần công khai")
	}
}

// Token do key ring ký phải qua authn với nguồn khoá là chính key ring (identity tự kiểm token của mình).
func TestTokenKiemDuocBangAuthn(t *testing.T) {
	ring := NewKeyRing("http://identity:8080", DefaultKeyPeriod, time.Now)
	token, _, err := ring.Issue(app.AccessTokenClaims{Subject: "acc-1", Kind: "customer", AuthenticatedAt: time.Now(),
		AuthenticationMethods: []string{"pwd"}})
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := authn.NewVerifierWithKeys("http://identity:8080", ring)
	if err != nil {
		t.Fatal(err)
	}
	user, err := verifier.Verify(context.Background(), token)
	if err != nil || user.ID != "acc-1" || user.Kind != "customer" {
		t.Fatalf("%+v %v", user, err)
	}
}
