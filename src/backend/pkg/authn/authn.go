// Package authn là adapter xác thực JWT (spec §3.2, §5.3): kiểm access token ES256 do identity ký với khoá lấy từ JWKS,
// rồi ghi người gọi vào ctx dưới dạng currentuser.User. Kiểu của thư viện JWT không ra khỏi gói này.
package authn

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"minibox/pkg/apperr"
	"minibox/pkg/currentuser"
	"minibox/pkg/httpx"
)

// Audience là aud bắt buộc của access token.
const Audience = "minibox"

// KeyRefreshInterval là chu kỳ tải lại JWKS, ngắn hơn nhiều chu kỳ xoay khoá (khoá kế tiếp được công bố trước).
const KeyRefreshInterval = 10 * time.Minute

// unknownKeyRetryInterval giới hạn tải lại JWKS khi gặp kid lạ, để token rác không làm tải liên tục.
const unknownKeyRetryInterval = 30 * time.Second

// ErrInvalidToken là lỗi 401 khi access token sai, hết hạn hoặc không kiểm được.
var ErrInvalidToken = apperr.New(apperr.Unauthorized, "auth.invalid_token", "Phiên đăng nhập không hợp lệ hoặc đã hết hạn")

// accessTokenClaims là nội dung access token (spec §3.2).
type accessTokenClaims struct {
	jwt.RegisteredClaims
	Kind                  string              `json:"kind"`
	Permissions           map[string][]string `json:"perms"`
	AuthenticatedAt       int64               `json:"auth_time"`
	AuthenticationMethods []string            `json:"amr"`
}

// Verifier kiểm chữ ký và claim của access token. Khoá công khai lấy từ <issuer>/.well-known/jwks.json, cache
// KeyRefreshInterval; gặp kid lạ thì tải lại ngay (tối đa một lần mỗi 30 giây) để nhận khoá vừa xoay.
// Dùng chung an toàn giữa các goroutine.
type Verifier struct {
	jwksURL    string
	httpClient *http.Client
	parser     *jwt.Parser

	mutex     sync.Mutex
	keys      map[string]*ecdsa.PublicKey
	fetchedAt time.Time
}

// NewVerifier tạo Verifier cho issuer (URL identity trong mạng nội bộ, khớp claim iss). Lỗi nếu issuer rỗng (fail-closed).
func NewVerifier(issuer string) (*Verifier, error) {
	issuer = strings.TrimRight(issuer, "/")
	if issuer == "" {
		return nil, errors.New("authn: thiếu issuer")
	}
	return &Verifier{
		jwksURL:    issuer + "/.well-known/jwks.json",
		httpClient: &http.Client{Timeout: 5 * time.Second},
		parser: jwt.NewParser(jwt.WithValidMethods([]string{"ES256"}), jwt.WithIssuer(issuer), jwt.WithAudience(Audience),
			jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(30*time.Second)),
	}, nil
}

// Verify kiểm token: alg chỉ ES256, kid có trong JWKS, chữ ký, exp/nbf/iat (lệch đồng hồ 30 giây), iss, aud, có sub;
// hợp lệ thì trả người gọi. Trả lỗi nếu token không hợp lệ hoặc không tải được JWKS khi chưa có khoá nào.
func (verifier *Verifier) Verify(ctx context.Context, token string) (currentuser.User, error) {
	var claims accessTokenClaims
	_, err := verifier.parser.ParseWithClaims(token, &claims, func(parsedToken *jwt.Token) (any, error) {
		keyID, _ := parsedToken.Header["kid"].(string)
		if keyID == "" {
			return nil, errors.New("thiếu kid")
		}
		return verifier.publicKey(ctx, keyID)
	})
	if err != nil {
		return currentuser.User{}, fmt.Errorf("authn: %w", err)
	}
	if claims.Subject == "" {
		return currentuser.User{}, errors.New("authn: thiếu sub")
	}
	user := currentuser.User{ID: claims.Subject, Kind: claims.Kind, Permissions: claims.Permissions,
		AuthenticationMethods: claims.AuthenticationMethods}
	if claims.AuthenticatedAt > 0 {
		user.AuthenticatedAt = time.Unix(claims.AuthenticatedAt, 0)
	}
	return user, nil
}

func (verifier *Verifier) publicKey(ctx context.Context, keyID string) (*ecdsa.PublicKey, error) {
	verifier.mutex.Lock()
	defer verifier.mutex.Unlock()
	cachedKey, cached := verifier.keys[keyID]
	age := time.Since(verifier.fetchedAt)
	if cached && age < KeyRefreshInterval {
		return cachedKey, nil
	}
	if !cached && verifier.keys != nil && age < unknownKeyRetryInterval {
		return nil, fmt.Errorf("kid %q không có trong JWKS", keyID)
	}
	keys, err := verifier.fetchKeys(ctx)
	if err != nil {
		if cached { // JWKS tạm lỗi: dùng khoá đã cache
			return cachedKey, nil
		}
		return nil, err
	}
	verifier.keys, verifier.fetchedAt = keys, time.Now()
	key, found := keys[keyID]
	if !found {
		return nil, fmt.Errorf("kid %q không có trong JWKS", keyID)
	}
	return key, nil
}

func (verifier *Verifier) fetchKeys(ctx context.Context) (map[string]*ecdsa.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, verifier.jwksURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := verifier.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("tải JWKS: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tải JWKS: HTTP %d", response.StatusCode)
	}
	var keySet struct {
		Keys []struct {
			KeyID     string `json:"kid"`
			KeyType   string `json:"kty"`
			Curve     string `json:"crv"`
			Algorithm string `json:"alg"`
			X         string `json:"x"`
			Y         string `json:"y"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, response.Body, 1<<20)).Decode(&keySet); err != nil {
		return nil, fmt.Errorf("đọc JWKS: %w", err)
	}
	keys := map[string]*ecdsa.PublicKey{}
	for _, jsonWebKey := range keySet.Keys {
		if jsonWebKey.KeyType != "EC" || jsonWebKey.Curve != "P-256" || jsonWebKey.Algorithm != "" && jsonWebKey.Algorithm != "ES256" {
			continue
		}
		xCoordinate, errX := base64.RawURLEncoding.DecodeString(jsonWebKey.X)
		yCoordinate, errY := base64.RawURLEncoding.DecodeString(jsonWebKey.Y)
		if errX != nil || errY != nil {
			continue
		}
		publicKey := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(xCoordinate), Y: new(big.Int).SetBytes(yCoordinate)}
		if _, err := publicKey.ECDH(); err != nil { // điểm không nằm trên đường cong
			continue
		}
		keys[jsonWebKey.KeyID] = publicKey
	}
	return keys, nil
}

// Middleware đọc header Authorization: không có → request ẩn danh đi tiếp (authz quyết định route nào cần đăng nhập);
// có nhưng không phải Bearer hợp lệ → 401 ProblemDetails ErrInvalidToken; hợp lệ → currentuser.User vào ctx.
func Middleware(verifier *Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authorization := r.Header.Get("Authorization")
			if authorization == "" {
				next.ServeHTTP(w, r)
				return
			}
			token, isBearer := strings.CutPrefix(authorization, "Bearer ")
			if !isBearer {
				httpx.WriteProblem(w, r, ErrInvalidToken)
				return
			}
			user, err := verifier.Verify(r.Context(), token)
			if err != nil {
				httpx.WriteProblem(w, r, ErrInvalidToken)
				return
			}
			next.ServeHTTP(w, r.WithContext(currentuser.With(r.Context(), user)))
		})
	}
}
