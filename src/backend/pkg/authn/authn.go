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

// unknownKeyRetryInterval là khoảng tối thiểu giữa hai lần tải JWKS (kid lạ, khoá cũ, hoặc lần tải trước lỗi), để token rác hay
// identity đang sập không làm tải liên tục.
const unknownKeyRetryInterval = 30 * time.Second

// MaxKeyAge là tuổi tối đa của khoá đã cache khi không tải lại được JWKS; quá hạn thì từ chối token (fail-closed).
const MaxKeyAge = time.Hour

// KeySource cung cấp khoá công khai ES256 theo kid: mặc định tải JWKS qua HTTP; identity dùng thẳng key ring của mình.
type KeySource interface {
	// PublicKey trả khoá của keyID, lỗi nếu không có hoặc không lấy được.
	PublicKey(ctx context.Context, keyID string) (*ecdsa.PublicKey, error)
}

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

// Verifier kiểm chữ ký và claim của access token với khoá từ một KeySource. Dùng chung an toàn giữa các goroutine.
type Verifier struct {
	keys   KeySource
	jwks   *jwksKeys // nguồn JWKS mặc định; nil khi dùng KeySource riêng
	parser *jwt.Parser
}

// NewVerifier tạo Verifier cho issuer (URL identity trong mạng nội bộ, khớp claim iss) với khoá lấy từ
// <issuer>/.well-known/jwks.json: cache KeyRefreshInterval; gặp kid lạ thì tải lại ngay; mọi lần tải cách nhau ít nhất 30 giây
// và chỉ một request tải tại một thời điểm (request khác chờ kết quả); JWKS lỗi thì dùng khoá đã cache tới MaxKeyAge rồi
// từ chối. Lỗi nếu issuer rỗng (fail-closed).
func NewVerifier(issuer string) (*Verifier, error) {
	issuer = strings.TrimRight(issuer, "/")
	if issuer == "" {
		return nil, errors.New("authn: thiếu issuer")
	}
	jwks := &jwksKeys{url: issuer + "/.well-known/jwks.json", httpClient: &http.Client{Timeout: 5 * time.Second}}
	verifier, err := NewVerifierWithKeys(issuer, jwks)
	if err != nil {
		return nil, err
	}
	verifier.jwks = jwks
	return verifier, nil
}

// NewVerifierWithKeys tạo Verifier cho issuer với khoá từ keys (identity tự kiểm token của mình bằng key ring nội bộ thay vì
// gọi JWKS qua HTTP). Luật kiểm như NewVerifier. Lỗi nếu issuer rỗng hoặc keys nil.
func NewVerifierWithKeys(issuer string, keys KeySource) (*Verifier, error) {
	issuer = strings.TrimRight(issuer, "/")
	if issuer == "" || keys == nil {
		return nil, errors.New("authn: thiếu issuer hoặc nguồn khoá")
	}
	return &Verifier{
		keys: keys,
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
		return verifier.keys.PublicKey(ctx, keyID)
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

// jwksKeys là KeySource tải JWKS qua HTTP (finding 595.9): mutex chỉ giữ khi đọc/ghi trạng thái, không giữ trong lúc tải;
// một lần tải tại một thời điểm (inflight), request khác chờ; lần tải lỗi vẫn ghi attemptedAt để áp unknownKeyRetryInterval.
type jwksKeys struct {
	url        string
	httpClient *http.Client

	mutex       sync.Mutex
	keys        map[string]*ecdsa.PublicKey
	fetchedAt   time.Time     // lần tải thành công gần nhất
	attemptedAt time.Time     // lần thử tải gần nhất (thành công hay lỗi)
	inflight    chan struct{} // khác nil khi đang tải; đóng khi xong
}

// PublicKey trả khoá keyID: khoá đã cache còn trong KeyRefreshInterval thì dùng ngay; không thì tải lại (nếu lần thử trước đã quá
// unknownKeyRetryInterval), tải lỗi thì dùng khoá cache chưa quá MaxKeyAge, quá nữa thì lỗi.
func (source *jwksKeys) PublicKey(ctx context.Context, keyID string) (*ecdsa.PublicKey, error) {
	for {
		source.mutex.Lock()
		cachedKey, cached := source.keys[keyID]
		now := time.Now()
		if cached && now.Sub(source.fetchedAt) < KeyRefreshInterval {
			source.mutex.Unlock()
			return cachedKey, nil
		}
		if inflight := source.inflight; inflight != nil {
			source.mutex.Unlock()
			select {
			case <-inflight:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if now.Sub(source.attemptedAt) < unknownKeyRetryInterval {
			fetchedAt := source.fetchedAt
			source.mutex.Unlock()
			if cached && now.Sub(fetchedAt) < MaxKeyAge {
				return cachedKey, nil // JWKS tạm lỗi: dùng khoá đã cache, chưa quá tuổi tối đa
			}
			return nil, fmt.Errorf("kid %q không có trong JWKS hoặc khoá đã quá hạn", keyID)
		}
		inflight := make(chan struct{})
		source.inflight, source.attemptedAt = inflight, now
		source.mutex.Unlock()

		// Tải bằng ctx không huỷ theo request đầu (timeout của httpClient vẫn áp): request đầu bị huỷ không làm hỏng lượt tải
		// mà request khác đang chờ.
		keys, err := source.fetch(context.WithoutCancel(ctx))
		source.mutex.Lock()
		if err == nil {
			source.keys, source.fetchedAt = keys, time.Now()
		}
		source.inflight = nil
		close(inflight)
		source.mutex.Unlock()
	}
}

func (source *jwksKeys) fetch(ctx context.Context) (map[string]*ecdsa.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source.url, nil)
	if err != nil {
		return nil, err
	}
	response, err := source.httpClient.Do(request)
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
