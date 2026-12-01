package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// Định dạng ciphertext: nonce(12) ‖ tag(16) ‖ ciphertext (như bản .NET, cột mfa_totp.secret_enc).
const (
	nonceSize = 12
	tagSize   = 16
)

// ErrCiphertextInvalid là lỗi khi ciphertext quá ngắn, bị sửa hoặc thuộc tài khoản khác (lỗi dữ liệu, không phải sai mã).
var ErrCiphertextInvalid = errors.New("security: ciphertext MFA không hợp lệ")

// AESGCMProtector cài app.SecretProtector bằng AES-256-GCM, AAD là id tài khoản. Không log secret; mất khoá = mọi secret TOTP vô
// hiệu. Dùng chung an toàn giữa goroutine.
type AESGCMProtector struct {
	aead cipher.AEAD
}

// NewAESGCMProtector tạo bộ mã hoá với key 32 byte (secret MFA_ENCRYPTION_KEY). Lỗi nếu key không dài 32 byte.
func NewAESGCMProtector(key []byte) (*AESGCMProtector, error) {
	if len(key) != 32 {
		return nil, errors.New("security: khoá mã hoá MFA phải dài 32 byte (AES-256)")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("security: khoá MFA: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("security: khoá MFA: %w", err)
	}
	return &AESGCMProtector{aead: aead}, nil
}

// Protect mã hoá secret của accountID.
func (protector *AESGCMProtector) Protect(accountID string, secret []byte) ([]byte, error) {
	additionalData, err := associatedData(accountID)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("security: sinh nonce: %w", err)
	}
	sealed := protector.aead.Seal(nil, nonce, secret, additionalData) // ciphertext ‖ tag
	ciphertext, tag := sealed[:len(secret)], sealed[len(secret):]
	output := make([]byte, 0, nonceSize+tagSize+len(secret))
	output = append(output, nonce...)
	output = append(output, tag...)
	return append(output, ciphertext...), nil
}

// Unprotect giải mã ciphertext của accountID; trả ErrCiphertextInvalid khi ngắn hơn nonce+tag hoặc sai tag (finding 173.61).
func (protector *AESGCMProtector) Unprotect(accountID string, encrypted []byte) ([]byte, error) {
	if len(encrypted) < nonceSize+tagSize {
		return nil, ErrCiphertextInvalid
	}
	additionalData, err := associatedData(accountID)
	if err != nil {
		return nil, err
	}
	nonce, tag, ciphertext := encrypted[:nonceSize], encrypted[nonceSize:nonceSize+tagSize], encrypted[nonceSize+tagSize:]
	sealed := append(append([]byte{}, ciphertext...), tag...)
	secret, err := protector.aead.Open(nil, nonce, sealed, additionalData)
	if err != nil {
		return nil, ErrCiphertextInvalid
	}
	return secret, nil
}

// associatedData trả 16 byte của id tài khoản theo thứ tự Guid.ToByteArray của .NET (3 nhóm đầu little-endian) để giải mã được
// secret đã lưu bởi bản .NET.
func associatedData(accountID string) ([]byte, error) {
	id, err := uuid.Parse(accountID)
	if err != nil {
		return nil, fmt.Errorf("security: id tài khoản: %w", err)
	}
	bytes := id[:]
	return []byte{bytes[3], bytes[2], bytes[1], bytes[0], bytes[5], bytes[4], bytes[7], bytes[6],
		bytes[8], bytes[9], bytes[10], bytes[11], bytes[12], bytes[13], bytes[14], bytes[15]}, nil
}
