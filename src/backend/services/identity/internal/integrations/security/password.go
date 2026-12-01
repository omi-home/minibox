// Package security cài các port bảo mật của app bằng thư viện mật mã: băm mật khẩu Argon2id, mã hoá secret TOTP AES-256-GCM,
// key ring ES256 xoay vòng và ký access token JWT. Kiểu của thư viện ngoài (jwt, ecdsa) không ra khỏi gói này.
package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"

	"minibox/services/identity/internal/app"
)

// Tham số Argon2id theo mức tối thiểu OWASP: 19 MiB, t=2, p=1 (spec §3.1); salt 16 byte, bản băm 32 byte (như bản .NET).
const (
	argon2Memory      = 19 * 1024
	argon2Iterations  = 2
	argon2Parallelism = 1
	argon2SaltLength  = 16
	argon2KeyLength   = 32
	argon2Version     = 19
)

// currentPrefix là tiền tố PHC của tham số hiện hành; bản băm khác tiền tố được báo cần băm lại.
var currentPrefix = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$", argon2Version, argon2Memory, argon2Iterations, argon2Parallelism)

// Argon2idHasher cài app.PasswordHasher. Mật khẩu chuẩn hoá Unicode NFKC trước khi băm/kiểm để cùng mật khẩu gõ bằng bàn phím
// khác (dựng sẵn/tổ hợp dấu) vẫn khớp (finding 173.46). Bản băm cũ (tham số khác, hoặc tạo trước khi chuẩn hoá NFKC) vẫn kiểm
// được và được báo PasswordRehashNeeded. Không giữ trạng thái: dùng chung an toàn.
type Argon2idHasher struct{}

// Hash băm password đã chuẩn hoá NFKC với salt ngẫu nhiên, trả chuỗi PHC $argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>.
func (Argon2idHasher) Hash(password string) (string, error) {
	salt := make([]byte, argon2SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("security: sinh salt: %w", err)
	}
	key := argon2.IDKey([]byte(norm.NFKC.String(password)), salt, argon2Iterations, argon2Memory, argon2Parallelism, argon2KeyLength)
	return currentPrefix + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key), nil
}

// Verify so khớp password với bản băm PHC Argon2id (thời gian hằng). Thử bản NFKC trước, rồi bản gốc nếu khác (bản băm tạo
// trước khi có chuẩn hoá → cần băm lại). Bản băm hỏng/không phải Argon2id trả PasswordFailed.
func (Argon2idHasher) Verify(hash, password string) app.PasswordVerification {
	parameters, ok := parsePHC(hash)
	if !ok {
		return app.PasswordFailed
	}
	normalized := norm.NFKC.String(password)
	if parameters.matches(normalized) {
		if strings.HasPrefix(hash, currentPrefix) && len(parameters.key) == argon2KeyLength {
			return app.PasswordMatched
		}
		return app.PasswordRehashNeeded
	}
	if normalized != password && parameters.matches(password) {
		return app.PasswordRehashNeeded
	}
	return app.PasswordFailed
}

// phcParameters là tham số và giá trị đọc từ chuỗi PHC Argon2id.
type phcParameters struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	salt, key   []byte
}

func (parameters phcParameters) matches(password string) bool {
	derived := argon2.IDKey([]byte(password), parameters.salt, parameters.iterations, parameters.memory, parameters.parallelism, uint32(len(parameters.key)))
	return subtle.ConstantTimeCompare(derived, parameters.key) == 1
}

// maxMemoryKiB chặn bản băm hỏng/giả khai bộ nhớ khổng lồ (DoS khi kiểm).
const maxMemoryKiB = 1 << 20

// parsePHC đọc $argon2id$v=19$m=<KiB>,t=<lần>,p=<luồng>$<salt base64>$<hash base64>; base64 có hoặc không padding.
func parsePHC(hash string) (phcParameters, bool) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2Version) {
		return phcParameters{}, false
	}
	var parameters phcParameters
	var parallelism uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &parameters.memory, &parameters.iterations, &parallelism); err != nil {
		return phcParameters{}, false
	}
	if parameters.memory == 0 || parameters.memory > maxMemoryKiB || parameters.iterations == 0 || parameters.iterations > 16 ||
		parallelism == 0 || parallelism > 16 {
		return phcParameters{}, false
	}
	parameters.parallelism = uint8(parallelism)
	var err error
	if parameters.salt, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(parts[4], "=")); err != nil || len(parameters.salt) < 8 {
		return phcParameters{}, false
	}
	if parameters.key, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(parts[5], "=")); err != nil || len(parameters.key) < 16 {
		return phcParameters{}, false
	}
	return parameters, true
}
