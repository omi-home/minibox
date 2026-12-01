package main

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/santhosh-tekuri/jsonschema/v6"

	database "minibox/database/schemas/identity"
	"minibox/internal/pgtest"
	"minibox/pkg/authn"
	"minibox/pkg/migrate"
	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/app/command"
	"minibox/services/identity/internal/domain"
	"minibox/services/identity/internal/integrations/email"
	"minibox/services/identity/internal/integrations/security"
	"minibox/services/identity/internal/integrations/social"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

// Mật khẩu dùng chung của tài khoản seed; passwordHash băm một lần cho cả gói (Argon2id chậm có chủ đích).
const password = "tra-sua-tran-chau-42"

var passwordHash = func() string {
	hash, err := security.Argon2idHasher{}.Hash(password)
	if err != nil {
		panic(err)
	}
	return hash
}()

// testClock là đồng hồ giả dùng chung cho app và key ring; bắt đầu ở giờ thật để token ký ra kiểm được bằng authn (exp/iat theo
// giờ thật). Test chỉ đẩy đồng hồ đi xa khi không gọi route cần đăng nhập sau đó. Dùng chung an toàn giữa goroutine.
type testClock struct {
	mutex sync.Mutex
	now   time.Time
}

func (clock *testClock) Now() time.Time {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	return clock.now
}

func (clock *testClock) Advance(duration time.Duration) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	clock.now = clock.now.Add(duration)
}

func (clock *testClock) Set(moment time.Time) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	clock.now = moment
}

// harness là identity chạy thật trên DB đã bootstrap + migrate (role identity_app), email/provider giả, authn thật với key ring.
type harness struct {
	t        *testing.T
	server   *httptest.Server
	migrator string
	clock    *testClock
	mail     *email.FakeSender
	keys     *security.KeyRing
	pool     *pgxpool.Pool
}

// newHarness dựng identity; configure (nếu có) sửa dependencies trước khi ghép (vd. bật đăng nhập số điện thoại).
func newHarness(t *testing.T, configure ...func(*dependencies)) *harness {
	t.Helper()
	migratorConnectionString, appConnectionString := pgtest.ServiceDB(t, adminConnectionString, serviceName)
	if err := migrate.Migrate(context.Background(), migratorConnectionString, serviceName, database.Scripts); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), appConnectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var handler http.Handler
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	clock := &testClock{now: time.Now().UTC().Truncate(time.Second)}
	protector, err := security.NewAESGCMProtector(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	keys := security.NewKeyRing(server.URL, security.DefaultKeyPeriod, clock.Now)
	mail := &email.FakeSender{}
	dependencies := dependencies{issuer: server.URL, keys: keys, protector: protector, mail: mail,
		links:     app.EmailLinks{VerifyEmailURL: "http://shop.test/verify-email", ResetPasswordURL: "http://shop.test/reset-password"},
		providers: []app.ExternalIdentityProvider{social.NewFake("google"), social.NewFake("facebook")}, now: clock.Now}
	for _, change := range configure {
		change(&dependencies)
	}
	verifier, err := authn.NewVerifierWithKeys(server.URL, keys)
	if err != nil {
		t.Fatal(err)
	}
	if handler, err = newAPI(pool, dependencies, authn.Middleware(verifier)); err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, server: server, migrator: migratorConnectionString, clock: clock, mail: mail, keys: keys, pool: pool}
}

// send gửi request JSON (body nil = không thân); route ghi luôn kèm Idempotency-Key mới như BFF. Trả mã và thân phản hồi.
func (harness *harness) send(method, path string, body any, bearer string) (int, []byte) {
	harness.t.Helper()
	var reader io.Reader
	if body != nil {
		content, err := json.Marshal(body)
		if err != nil {
			harness.t.Fatal(err)
		}
		reader = bytes.NewReader(content)
	}
	request, err := http.NewRequest(method, harness.server.URL+path, reader)
	if err != nil {
		harness.t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		request.Header.Set("Idempotency-Key", uuid.NewString())
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		harness.t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		harness.t.Fatal(err)
	}
	return response.StatusCode, content
}

func (harness *harness) post(path string, body any, bearer string) (int, []byte) {
	harness.t.Helper()
	return harness.send(http.MethodPost, path, body, bearer)
}

// expect gửi request và đòi mã want, trả thân.
func (harness *harness) expect(want int, method, path string, body any, bearer string) []byte {
	harness.t.Helper()
	status, content := harness.send(method, path, body, bearer)
	if status != want {
		harness.t.Fatalf("%s %s = %d %s, muốn %d", method, path, status, content, want)
	}
	return content
}

// tokenResponse là TokenResponse của hợp đồng.
type tokenResponse struct {
	AccessToken           string
	AccessTokenExpiresAt  time.Time
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
	AuthMethods           []string
	MfaRequired           bool
}

// problem là ProblemDetails trả về.
type problem struct {
	Code    string
	Details []string
}

func decode[T any](t *testing.T, content []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(content, &value); err != nil {
		t.Fatalf("giải mã %s: %v", content, err)
	}
	return value
}

// login đăng nhập mật khẩu, trả mã và (khi 200) cặp token; lỗi thì code là mã lỗi.
func (harness *harness) login(identifier, loginPassword, ip string) (int, tokenResponse, string) {
	harness.t.Helper()
	status, content := harness.post("/auth/login", map[string]string{"identifier": identifier, "password": loginPassword, "ip": ip}, "")
	if status == http.StatusOK {
		return status, decode[tokenResponse](harness.t, content), ""
	}
	return status, tokenResponse{}, decode[problem](harness.t, content).Code
}

// mustLogin đăng nhập bằng password, đòi 200.
func (harness *harness) mustLogin(identifier string) tokenResponse {
	harness.t.Helper()
	status, tokens, code := harness.login(identifier, password, "10.0.0.1")
	if status != http.StatusOK {
		harness.t.Fatalf("đăng nhập %s = %d %s", identifier, status, code)
	}
	return tokens
}

// refresh làm mới, trả mã và cặp token.
func (harness *harness) refresh(refreshToken string) (int, tokenResponse) {
	harness.t.Helper()
	status, content := harness.post("/auth/refresh", map[string]string{"refreshToken": refreshToken}, "")
	if status == http.StatusOK {
		return status, decode[tokenResponse](harness.t, content)
	}
	return status, tokenResponse{}
}

// addAccount chèn tài khoản (mật khẩu chung nếu withPassword, email đã xác minh nếu verified) bằng role migrator, trả id.
func (harness *harness) addAccount(kind domain.Kind, emailAddress, username string, withPassword, verified bool) string {
	harness.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	nullable := func(value string) string {
		if value == "" {
			return "NULL"
		}
		return "'" + value + "'"
	}
	hash, verifiedAt := "NULL", "NULL"
	if withPassword {
		hash = "'" + passwordHash + "'"
	}
	if verified {
		verifiedAt = "now()"
	}
	harness.exec("INSERT INTO account (id, kind, email, username, password_hash, email_verified_at) VALUES ('" + id + "', '" + string(kind) +
		"', " + nullable(emailAddress) + ", " + nullable(username) + ", " + hash + ", " + verifiedAt + ")")
	return id
}

func (harness *harness) exec(sql string) {
	harness.t.Helper()
	pgtest.Exec(harness.t, harness.migrator, sql)
}

func scalar[T any](harness *harness, sql string) T {
	harness.t.Helper()
	return pgtest.Scalar[T](harness.t, harness.migrator, sql)
}

// token ký access token như identity cho accountID (perms nil = không quyền), xác thực cách authAge, amr mặc định pwd+mfa.
func (harness *harness) token(accountID string, kind domain.Kind, permissions map[string][]string, authAge time.Duration, authMethods ...string) string {
	harness.t.Helper()
	if len(authMethods) == 0 {
		authMethods = []string{"pwd", "mfa"}
	}
	token, _, err := harness.keys.Issue(app.AccessTokenClaims{Subject: accountID, Kind: string(kind), Permissions: permissions,
		AuthenticatedAt: harness.clock.Now().Add(-authAge), AuthenticationMethods: authMethods})
	if err != nil {
		harness.t.Fatal(err)
	}
	return token
}

// mailsTo trả email đã gửi tới address.
func (harness *harness) mailsTo(address string) []app.EmailMessage {
	var result []app.EmailMessage
	for _, message := range harness.mail.Sent() {
		if message.To == address {
			result = append(result, message)
		}
	}
	return result
}

var (
	verificationCodePattern = regexp.MustCompile(`của bạn: (\d{6})`)
	tokenPattern            = regexp.MustCompile(`\?token=([A-Za-z0-9_-]+)`)
	sixDigitPattern         = regexp.MustCompile(`\b\d{6}\b`)
)

// lastMatch trả nhóm 1 của pattern trong email gần nhất tới address.
func (harness *harness) lastMatch(address string, pattern *regexp.Regexp) string {
	harness.t.Helper()
	mails := harness.mailsTo(address)
	if len(mails) == 0 {
		harness.t.Fatalf("không có email tới %s", address)
	}
	match := pattern.FindStringSubmatch(mails[len(mails)-1].Body)
	if match == nil {
		harness.t.Fatalf("email tới %s không khớp %s: %s", address, pattern, mails[len(mails)-1].Body)
	}
	return match[len(match)-1]
}

// totpNow tính mã TOTP hiện tại (theo đồng hồ giả) của secret Base32.
func (harness *harness) totpNow(secretBase32 string) string {
	harness.t.Helper()
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secretBase32)
	if err != nil {
		harness.t.Fatal(err)
	}
	return domain.TOTPCode(secret, domain.TOTPStepAt(harness.clock.Now()))
}

// enroll bật MFA cho phiên accessToken, trả secret và mã khôi phục; đẩy đồng hồ một bước để mã vừa dùng không dùng lại.
func (harness *harness) enroll(accessToken string) (string, []string) {
	harness.t.Helper()
	enrollment := decode[struct{ Secret, OtpauthUri string }](harness.t,
		harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/enrollment", nil, accessToken))
	codes := decode[[]string](harness.t, harness.expect(http.StatusOK, http.MethodPost, "/auth/mfa/enrollment/confirm",
		map[string]string{"code": harness.totpNow(enrollment.Secret)}, accessToken))
	harness.clock.Advance(domain.TOTPStep)
	return enrollment.Secret, codes
}

// eventSchema nạp JSON Schema contracts/events/<name> ở gốc repo.
func eventSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	content, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", "..", "..", "contracts", "events", name))
	if err != nil {
		t.Fatal(err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	url := "https://minibox.vn/contracts/events/" + name
	if err := compiler.AddResource(url, document); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile(url)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func validate(t *testing.T, schema *jsonschema.Schema, payload string) error {
	t.Helper()
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(instance)
}

// phoneLogin bật cờ đăng nhập bằng số điện thoại.
func phoneLogin(dependencies *dependencies) {
	dependencies.features = command.LoginFeatures{PhoneLogin: true}
}
