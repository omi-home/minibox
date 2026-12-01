package security

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"minibox/pkg/authn"
	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// DefaultKeyPeriod là chu kỳ xoay khoá ký mặc định.
const DefaultKeyPeriod = 24 * time.Hour

// KeyRing là khoá ký ES256 xoay theo chu kỳ cố định. JWKS công bố khoá chu kỳ trước (token còn hạn), hiện tại và kế tiếp (công
// bố trước khi dùng nên service cache JWKS không gặp kid lạ lúc xoay). Cài app.AccessTokenIssuer, app.SigningKeys và
// authn.KeySource (identity tự kiểm token của mình). Dùng chung an toàn giữa goroutine.
// ponytail: khoá chỉ nằm trong bộ nhớ (không private key nào ở đĩa/DB) — identity khởi động lại làm access token cũ (≤ 5 phút)
// bị từ chối và BFF refresh lại; chạy nhiều instance identity thì phải chuyển key ring sang kho dùng chung.
type KeyRing struct {
	issuer string
	period time.Duration
	now    func() time.Time

	mutex sync.Mutex
	keys  map[int64]signingKey // slot (số chu kỳ kể từ epoch) → khoá
}

type signingKey struct {
	id         string
	privateKey *ecdsa.PrivateKey
}

// NewKeyRing tạo key ring cho issuer (URL nội bộ của identity, giá trị iss) xoay mỗi period, đồng hồ now.
func NewKeyRing(issuer string, period time.Duration, now func() time.Time) *KeyRing {
	return &KeyRing{issuer: strings.TrimRight(issuer, "/"), period: period, now: now, keys: map[int64]signingKey{}}
}

// refresh gỡ khoá cũ hơn chu kỳ trước, sinh khoá hiện tại và kế tiếp nếu chưa có; trả slot hiện tại. Gọi khi giữ mutex.
func (ring *KeyRing) refresh() (int64, error) {
	slot := ring.now().UnixMilli() / ring.period.Milliseconds()
	for existing := range ring.keys {
		if existing < slot-1 {
			delete(ring.keys, existing)
		}
	}
	for next := slot; next <= slot+1; next++ {
		if _, ok := ring.keys[next]; ok {
			continue
		}
		privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return 0, fmt.Errorf("security: sinh khoá ký: %w", err)
		}
		keyID := make([]byte, 16)
		_, _ = rand.Read(keyID)
		ring.keys[next] = signingKey{id: base64.RawURLEncoding.EncodeToString(keyID), privateKey: privateKey}
	}
	return slot, nil
}

// published trả khoá đang công bố, mới nhất trước. Gọi khi giữ mutex, sau refresh.
func (ring *KeyRing) published() []signingKey {
	slots := make([]int64, 0, len(ring.keys))
	for slot := range ring.keys {
		slots = append(slots, slot)
	}
	slices.Sort(slots)
	slices.Reverse(slots)
	keys := make([]signingKey, 0, len(slots))
	for _, slot := range slots {
		keys = append(keys, ring.keys[slot])
	}
	return keys
}

// CurrentKeyID trả kid của khoá đang dùng để ký.
func (ring *KeyRing) CurrentKeyID() (string, error) {
	ring.mutex.Lock()
	defer ring.mutex.Unlock()
	slot, err := ring.refresh()
	if err != nil {
		return "", err
	}
	return ring.keys[slot].id, nil
}

// PublishedKeys cài app.SigningKeys: phần công khai (x, y) của khoá đang công bố, mới nhất trước; không có phần riêng (d).
func (ring *KeyRing) PublishedKeys() []app.JSONWebKey {
	ring.mutex.Lock()
	defer ring.mutex.Unlock()
	_, _ = ring.refresh() // lỗi sinh khoá (rand) không xảy ra trên Go ≥ 1.24; khoá đã có vẫn công bố
	keys := ring.published()
	result := make([]app.JSONWebKey, 0, len(keys))
	for _, key := range keys {
		result = append(result, app.JSONWebKey{KeyType: "EC", Curve: "P-256", Use: "sig", Algorithm: "ES256", KeyID: key.id,
			X: base64.RawURLEncoding.EncodeToString(key.privateKey.X.FillBytes(make([]byte, 32))),
			Y: base64.RawURLEncoding.EncodeToString(key.privateKey.Y.FillBytes(make([]byte, 32)))})
	}
	return result
}

// PublicKey cài authn.KeySource bằng khoá đang công bố.
func (ring *KeyRing) PublicKey(_ context.Context, keyID string) (*ecdsa.PublicKey, error) {
	ring.mutex.Lock()
	defer ring.mutex.Unlock()
	if _, err := ring.refresh(); err != nil {
		return nil, err
	}
	for _, key := range ring.keys {
		if key.id == keyID {
			return &key.privateKey.PublicKey, nil
		}
	}
	return nil, fmt.Errorf("security: kid %q không thuộc key ring", keyID)
}

var _ authn.KeySource = (*KeyRing)(nil)

// accessTokenClaims là nội dung access token (spec §3.2), khớp claim pkg/authn đọc.
type accessTokenClaims struct {
	jwt.RegisteredClaims
	Kind                  string              `json:"kind"`
	Permissions           map[string][]string `json:"perms"`
	AuthenticatedAt       int64               `json:"auth_time"`
	AuthenticationMethods []string            `json:"amr"`
}

// Issue cài app.AccessTokenIssuer: ký JWT ES256 (kid của khoá hiện tại) hạn domain.AccessTokenLifetime, mang iss, aud
// (authn.Audience), sub, kind, perms, auth_time, amr, jti ngẫu nhiên, iat/nbf = bây giờ.
func (ring *KeyRing) Issue(claims app.AccessTokenClaims) (string, time.Time, error) {
	ring.mutex.Lock()
	slot, err := ring.refresh()
	key := ring.keys[slot]
	ring.mutex.Unlock()
	if err != nil {
		return "", time.Time{}, err
	}
	now := ring.now().Truncate(time.Second)
	expiresAt := now.Add(domain.AccessTokenLifetime)
	tokenID := make([]byte, 16)
	_, _ = rand.Read(tokenID)
	permissions := claims.Permissions
	if permissions == nil {
		permissions = map[string][]string{}
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, accessTokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{Issuer: ring.issuer, Audience: jwt.ClaimStrings{authn.Audience}, Subject: claims.Subject,
			IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expiresAt),
			ID: base64.RawURLEncoding.EncodeToString(tokenID)},
		Kind: claims.Kind, Permissions: permissions, AuthenticatedAt: claims.AuthenticatedAt.Unix(),
		AuthenticationMethods: claims.AuthenticationMethods,
	})
	token.Header["kid"] = key.id
	signed, err := token.SignedString(key.privateKey)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("security: ký access token: %w", err)
	}
	return signed, expiresAt, nil
}
