package authn

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"minibox/pkg/currentuser"
)

// fakeIdentity giả lập identity: công bố JWKS các khoá đang có (thêm khoá = xoay khoá) và ký token.
type fakeIdentity struct {
	*httptest.Server
	mutex        sync.Mutex
	privateKeys  map[string]*ecdsa.PrivateKey
	jwksRequests int
}

func newFakeIdentity(t *testing.T) *fakeIdentity {
	identity := &fakeIdentity{privateKeys: map[string]*ecdsa.PrivateKey{}}
	identity.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		identity.mutex.Lock()
		defer identity.mutex.Unlock()
		identity.jwksRequests++
		var keys []map[string]string
		for keyID, privateKey := range identity.privateKeys {
			keys = append(keys, map[string]string{"kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "kid": keyID,
				"x": base64.RawURLEncoding.EncodeToString(privateKey.X.FillBytes(make([]byte, 32))),
				"y": base64.RawURLEncoding.EncodeToString(privateKey.Y.FillBytes(make([]byte, 32)))})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	t.Cleanup(identity.Close)
	identity.rotate("key-1")
	return identity
}

func (identity *fakeIdentity) rotate(keyID string) {
	privateKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	identity.mutex.Lock()
	identity.privateKeys[keyID] = privateKey
	identity.mutex.Unlock()
}

// validClaims là claim của một access token nhân viên hợp lệ; test sửa từng claim để tạo ca sai.
func (identity *fakeIdentity) validClaims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{"iss": identity.URL, "aud": Audience, "sub": "account-1", "kind": "staff",
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "auth_time": now.Unix(), "amr": []string{"pwd", "mfa"},
		"perms": map[string]any{"*": []any{"catalog.product.read", nil}, "wh:2": []string{"inventory.adjustment.approve"}}}
}

// claimsWith trả validClaims với claim name đổi thành value (value nil = bỏ claim).
func (identity *fakeIdentity) claimsWith(name string, value any) jwt.MapClaims {
	claims := identity.validClaims()
	if value == nil {
		delete(claims, name)
	} else {
		claims[name] = value
	}
	return claims
}

// sign ký claims bằng khoá keyID; keyID rỗng = ký bằng key-1 nhưng không gắn kid.
func (identity *fakeIdentity) sign(t *testing.T, keyID string, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	signingKeyID := keyID
	if keyID == "" {
		signingKeyID = "key-1"
	} else {
		token.Header["kid"] = keyID
	}
	identity.mutex.Lock()
	privateKey := identity.privateKeys[signingKeyID]
	identity.mutex.Unlock()
	signed, err := token.SignedString(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestVerifyTokenHopLe(t *testing.T) {
	identity := newFakeIdentity(t)
	verifier, _ := NewVerifier(identity.URL + "/")
	user, err := verifier.Verify(context.Background(), identity.sign(t, "key-1", identity.validClaims()))
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "account-1" || user.Kind != "staff" || !user.HasMFA() || user.AuthenticatedAt.IsZero() ||
		user.Permissions["wh:2"][0] != "inventory.adjustment.approve" || user.Permissions["*"][1] != "" {
		t.Fatalf("%+v", user)
	}
}

func TestVerifyTuChoiTokenSai(t *testing.T) {
	identity := newFakeIdentity(t)
	otherIdentity := newFakeIdentity(t)
	otherIdentity.rotate("unknown-key")
	verifier, _ := NewVerifier(identity.URL)

	hmacToken := jwt.NewWithClaims(jwt.SigningMethodHS256, identity.validClaims())
	hmacToken.Header["kid"] = "key-1"
	hmacSigned, _ := hmacToken.SignedString([]byte("secret"))
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, identity.validClaims()).SignedString(jwt.UnsafeAllowNoneSignatureType)

	for name, token := range map[string]string{
		"HS256":                hmacSigned,
		"alg none":             unsigned,
		"sai aud":              identity.sign(t, "key-1", identity.claimsWith("aud", "khac")),
		"sai iss":              identity.sign(t, "key-1", identity.claimsWith("iss", "http://khac")),
		"hết hạn":              identity.sign(t, "key-1", identity.claimsWith("exp", time.Now().Add(-time.Minute).Unix())),
		"thiếu exp":            identity.sign(t, "key-1", identity.claimsWith("exp", nil)),
		"thiếu sub":            identity.sign(t, "key-1", identity.claimsWith("sub", "")),
		"khoá của bên khác":    otherIdentity.sign(t, "key-1", identity.validClaims()),
		"thiếu kid":            identity.sign(t, "", identity.validClaims()),
		"kid không có":         otherIdentity.sign(t, "unknown-key", identity.validClaims()),
		"chuỗi không phải JWT": "abc.def.ghi",
	} {
		if _, err := verifier.Verify(context.Background(), token); err == nil {
			t.Errorf("%s: phải bị từ chối", name)
		}
	}
}

func TestXoayKhoaTaiLaiJWKS(t *testing.T) {
	identity := newFakeIdentity(t)
	verifier, _ := NewVerifier(identity.URL)
	if _, err := verifier.Verify(context.Background(), identity.sign(t, "key-1", identity.validClaims())); err != nil {
		t.Fatal(err)
	}
	identity.rotate("key-2")
	verifier.jwks.attemptedAt = time.Now().Add(-time.Minute) // qua khoảng chống tải dồn khi gặp kid lạ
	if _, err := verifier.Verify(context.Background(), identity.sign(t, "key-2", identity.validClaims())); err != nil {
		t.Fatalf("khoá mới phải được nhận sau khi tải lại JWKS: %v", err)
	}
	requestsBefore := identity.jwksRequests
	for range 5 {
		_, _ = verifier.Verify(context.Background(), identity.sign(t, "key-1", identity.validClaims()))
	}
	if identity.jwksRequests != requestsBefore {
		t.Fatal("khoá đã cache thì không tải lại JWKS")
	}
}

// JWKS sập: khoá đã cache vẫn dùng (không tải lại mỗi request) tới MaxKeyAge, quá hạn thì từ chối (finding 595.9).
func TestJWKSLoiDungKhoaCacheToiTuoiToiDa(t *testing.T) {
	identity := newFakeIdentity(t)
	verifier, _ := NewVerifier(identity.URL)
	token := identity.sign(t, "key-1", identity.validClaims())
	if _, err := verifier.Verify(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	identity.Close()
	verifier.jwks.fetchedAt = time.Now().Add(-KeyRefreshInterval - time.Second) // khoá cũ: phải thử tải lại
	verifier.jwks.attemptedAt = time.Time{}
	for range 5 {
		if _, err := verifier.Verify(context.Background(), token); err != nil {
			t.Fatalf("JWKS lỗi mà khoá cache chưa quá MaxKeyAge phải dùng được: %v", err)
		}
	}
	if attempted := verifier.jwks.attemptedAt; attempted.IsZero() || time.Since(attempted) > time.Minute {
		t.Fatal("lần tải lỗi phải được ghi để áp khoảng chờ, không tải lại mỗi request")
	}
	verifier.jwks.fetchedAt = time.Now().Add(-MaxKeyAge - time.Second)
	if _, err := verifier.Verify(context.Background(), token); err == nil {
		t.Fatal("khoá quá MaxKeyAge mà không tải lại được phải bị từ chối")
	}
}

// Nhiều request cùng gặp kid lạ chỉ gây một lần tải JWKS.
func TestKidLaChiTaiMotLan(t *testing.T) {
	identity := newFakeIdentity(t)
	verifier, _ := NewVerifier(identity.URL)
	identity.rotate("key-2")
	token := identity.sign(t, "key-2", identity.validClaims())
	var waitGroup sync.WaitGroup
	for range 20 {
		waitGroup.Go(func() { _, _ = verifier.Verify(context.Background(), token) })
	}
	waitGroup.Wait()
	if identity.jwksRequests != 1 {
		t.Fatalf("tải JWKS %d lần, muốn 1", identity.jwksRequests)
	}
}

func TestMiddleware(t *testing.T) {
	identity := newFakeIdentity(t)
	verifier, _ := NewVerifier(identity.URL)
	var seenUser *currentuser.User
	handler := Middleware(verifier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, ok := currentuser.From(r.Context()); ok {
			seenUser = &user
		}
	}))
	serve := func(authorization string) int {
		seenUser = nil
		request := httptest.NewRequest("GET", "/", nil)
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	if serve("") != 200 || seenUser != nil {
		t.Fatal("không có token → ẩn danh đi tiếp")
	}
	if serve("Bearer "+identity.sign(t, "key-1", identity.validClaims())) != 200 || seenUser == nil || seenUser.ID != "account-1" {
		t.Fatal("token hợp lệ → có người gọi trong ctx")
	}
	if serve("Bearer khong-hop-le") != 401 || serve("Basic abc") != 401 {
		t.Fatal("token sai → 401")
	}
}

func TestNewVerifierThieuIssuer(t *testing.T) {
	if _, err := NewVerifier("/"); err == nil {
		t.Fatal("issuer rỗng phải lỗi")
	}
}
