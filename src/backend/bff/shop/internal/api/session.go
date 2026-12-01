package api

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"
)

// ponytail: Sealer, sessionRefresher và cookieWriter chép từ bff/admin/internal/api/session.go (spec §1.1: mỗi app một BFF, không
// dùng chung gói); khác: nhiều cookie (phiên, luồng OAuth, liên kết), phiên có mfaRequired.

// Tên cookie; tiền tố __Host- buộc Secure, Path=/, không Domain (cookie riêng của app shop). Giữ như bản Next cũ để phiên đang
// dùng không mất khi chuyển sang BFF Go.
const (
	// SessionCookie giữ phiên của khách.
	SessionCookie = "__Host-minibox_shop"
	// OAuthCookie giữ state + PKCE verifier từ lúc chuyển sang provider tới lúc provider chuyển về (10 phút).
	OAuthCookie = "__Host-minibox_oauth"
	// LinkCookie giữ yêu cầu liên kết Google/Facebook khi email của provider đã có tài khoản (sống bằng hạn yêu cầu bên identity).
	LinkCookie = "__Host-minibox_link"
)

// shortCookieMaxAge là thời hạn của OAuthCookie và LinkCookie (giây).
const shortCookieMaxAge = 600

// refreshBefore: access token còn ít hơn chừng này thì làm mới trước khi gọi service.
const refreshBefore = 30 * time.Second

// refreshResultRetention: giữ kết quả làm mới cho request đến muộn còn mang cookie cũ, vì identity coi refresh token đã xoay
// bị dùng lại là bị đánh cắp và thu hồi cả phiên (173.57).
const refreshResultRetention = 30 * time.Second

// Session là cặp token identity trả về; chỉ nằm phía BFF, trình duyệt giữ bản mã hoá trong cookie. MfaRequired = mới qua mật
// khẩu mà tài khoản đã bật MFA: chỉ dùng được cho bước nhập mã, chưa coi là đã đăng nhập (247.18).
type Session struct {
	AccessToken           string    `json:"accessToken"`
	AccessTokenExpiresAt  time.Time `json:"accessTokenExpiresAt"`
	RefreshToken          string    `json:"refreshToken"`
	RefreshTokenExpiresAt time.Time `json:"refreshTokenExpiresAt"`
	AuthMethods           []string  `json:"authMethods"`
	MfaRequired           bool      `json:"mfaRequired"`
}

// oauthFlow là dữ liệu trong OAuthCookie: provider đang chạy, state chống CSRF, PKCE verifier và locale để quay về đúng trang.
type oauthFlow struct {
	Provider string `json:"provider"`
	State    string `json:"state"`
	Verifier string `json:"verifier"`
	Locale   string `json:"locale"`
}

// socialLink là yêu cầu liên kết đang chờ xác minh trong LinkCookie: link token identity cấp (không tới trình duyệt dạng rõ)
// và provider để hiển thị.
type socialLink struct {
	Token    string `json:"token"`
	Provider string `json:"provider"`
}

// Sealer mã hoá/giải mã giá trị cookie bằng AES-256-GCM, AAD là tên cookie (bản mã của cookie này không dán được sang cookie
// khác). Bố cục (base64url): nonce 12 byte | tag 16 byte | bản mã, giống bản Next cũ.
type Sealer struct {
	aead cipher.AEAD
}

// NewSealer tạo sealer từ khoá 32 byte (SHOP_SESSION_KEY).
func NewSealer(key []byte) (*Sealer, error) {
	if len(key) != 32 {
		return nil, errors.New("api: khoá phiên phải dài 32 byte")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

// Seal mã hoá data (JSON) thành giá trị của cookie name.
func (sealer *Sealer) Seal(name string, data any) (string, error) {
	plaintext, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, sealer.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := sealer.aead.Seal(nil, nonce, plaintext, []byte(name))
	ciphertext, tag := sealed[:len(sealed)-sealer.aead.Overhead()], sealed[len(sealed)-sealer.aead.Overhead():]
	return base64.RawURLEncoding.EncodeToString(slices.Concat(nonce, tag, ciphertext)), nil
}

// Open giải mã value của cookie name vào target; false nếu rỗng, bị sửa, sai cookie hoặc sai khoá.
func (sealer *Sealer) Open(name, value string, target any) bool {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	nonceSize, tagSize := sealer.aead.NonceSize(), sealer.aead.Overhead()
	if err != nil || len(raw) < nonceSize+tagSize {
		return false
	}
	nonce, tag, ciphertext := raw[:nonceSize], raw[nonceSize:nonceSize+tagSize], raw[nonceSize+tagSize:]
	plaintext, err := sealer.aead.Open(nil, nonce, slices.Concat(ciphertext, tag), []byte(name))
	return err == nil && json.Unmarshal(plaintext, target) == nil
}

// openSession giải mã cookie phiên; nil nếu hỏng hoặc refresh token đã hết hạn lúc now (cookie lộ không dùng lại được sau khi
// phiên hết hạn, 173.171).
func (sealer *Sealer) openSession(value string, now time.Time) *Session {
	var session Session
	if !sealer.Open(SessionCookie, value, &session) || !now.Before(session.RefreshTokenExpiresAt) {
		return nil
	}
	return &session
}

// refreshOutcome là kết quả đổi refresh token: phiên mới, bị từ chối (hết hạn/thu hồi) hoặc identity tạm lỗi.
type refreshOutcome struct {
	session     *Session
	unavailable bool
}

// sessionRefresher đổi refresh token lấy phiên mới, gom các request đồng thời cùng token thành một lần gọi identity.
// Dùng chung an toàn giữa goroutine.
//
// ponytail: gom trong một tiến trình; chạy nhiều instance bff-shop thì cần sticky session hoặc khoá chung (173.172).
type sessionRefresher struct {
	exchange func(ctx context.Context, refreshToken string) refreshOutcome

	mutex    sync.Mutex
	inflight map[string]*refreshCall
}

type refreshCall struct {
	done    chan struct{}
	outcome refreshOutcome
}

// Refresh trả kết quả làm mới refreshToken. Thành công hoặc bị từ chối được giữ refreshResultRetention; identity tạm lỗi thì
// bỏ ngay để request sau thử lại.
func (refresher *sessionRefresher) Refresh(ctx context.Context, refreshToken string) refreshOutcome {
	refresher.mutex.Lock()
	call, ok := refresher.inflight[refreshToken]
	if !ok {
		call = &refreshCall{done: make(chan struct{})}
		if refresher.inflight == nil {
			refresher.inflight = map[string]*refreshCall{}
		}
		refresher.inflight[refreshToken] = call
	}
	refresher.mutex.Unlock()
	if !ok {
		// Không gắn với huỷ của request đầu: request khác đang chờ cùng kết quả.
		call.outcome = refresher.exchange(context.WithoutCancel(ctx), refreshToken)
		close(call.done)
		forget := func() {
			refresher.mutex.Lock()
			delete(refresher.inflight, refreshToken)
			refresher.mutex.Unlock()
		}
		if call.outcome.unavailable {
			forget()
		} else {
			time.AfterFunc(refreshResultRetention, forget)
		}
	}
	select {
	case <-call.done:
		return call.outcome
	case <-ctx.Done():
		return refreshOutcome{unavailable: true}
	}
}

// requestState là cookie của một request: phiên (đã làm mới), cookie luồng OAuth và liên kết đã giải mã; handler đổi phiên
// hoặc đặt cookie khác, cookieWriter ghi Set-Cookie trước khi gửi header.
type requestState struct {
	session        *Session
	sessionChanged bool
	flow           *oauthFlow
	link           *socialLink
	cookies        []*http.Cookie
}

type requestStateKey struct{}

func stateFrom(ctx context.Context) *requestState {
	state, ok := ctx.Value(requestStateKey{}).(*requestState)
	if !ok {
		return &requestState{}
	}
	return state
}

// currentSession trả phiên của request (đã làm mới), nil nếu không có.
func currentSession(ctx context.Context) *Session { return stateFrom(ctx).session }

// replaceSession đặt phiên mới cho request; response mang cookie mới.
func replaceSession(ctx context.Context, session *Session) {
	state := stateFrom(ctx)
	state.session, state.sessionChanged = session, true
}

// clearSession bỏ phiên của request; response xoá cookie.
func clearSession(ctx context.Context) { replaceSession(ctx, nil) }

// setShortCookie đặt cookie name (OAuthCookie, LinkCookie) chứa data mã hoá, sống shortCookieMaxAge.
func (server *Server) setShortCookie(ctx context.Context, name string, data any) error {
	value, err := server.sealer.Seal(name, data)
	if err != nil {
		return err
	}
	state := stateFrom(ctx)
	state.cookies = append(state.cookies, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode, MaxAge: shortCookieMaxAge})
	return nil
}

// deleteCookie xoá cookie name ở trình duyệt.
func deleteCookie(ctx context.Context, name string) {
	state := stateFrom(ctx)
	state.cookies = append(state.cookies, &http.Cookie{Name: name, Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode, MaxAge: -1})
}

// cookieWriter ghi Set-Cookie theo requestState ngay trước header đầu tiên.
type cookieWriter struct {
	http.ResponseWriter
	state   *requestState
	sealer  *Sealer
	written bool
}

func (writer *cookieWriter) WriteHeader(status int) {
	if !writer.written {
		writer.written = true
		writer.setCookies()
	}
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *cookieWriter) Write(body []byte) (int, error) {
	if !writer.written {
		writer.WriteHeader(http.StatusOK)
	}
	return writer.ResponseWriter.Write(body)
}

func (writer *cookieWriter) setCookies() {
	if writer.state.sessionChanged {
		cookie := &http.Cookie{Name: SessionCookie, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: -1}
		if session := writer.state.session; session != nil {
			if value, err := writer.sealer.Seal(SessionCookie, session); err == nil {
				cookie.Value, cookie.MaxAge, cookie.Expires = value, 0, session.RefreshTokenExpiresAt
			}
		}
		http.SetCookie(writer.ResponseWriter, cookie)
	}
	for _, cookie := range writer.state.cookies {
		http.SetCookie(writer.ResponseWriter, cookie)
	}
}

// cookies đọc cookie phiên, luồng OAuth và liên kết; làm mới access token sắp hết hạn của phiên đã đăng nhập đủ (identity từ
// chối → bỏ phiên; identity tạm lỗi → giữ phiên cũ, không đăng xuất oan, 208.1); đặt requestState vào ctx, bọc ResponseWriter
// để ghi cookie, và đánh dấu mọi response no-store (dữ liệu theo khách, 595.45).
func cookies(sealer *Sealer, refresher *sessionRefresher, now func() time.Time) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			state := &requestState{}
			if cookie, err := r.Cookie(SessionCookie); err == nil {
				state.session = sealer.openSession(cookie.Value, now())
				state.sessionChanged = state.session == nil // cookie hỏng/hết hạn: xoá
			}
			if session := state.session; session != nil && !session.MfaRequired && session.AccessTokenExpiresAt.Sub(now()) < refreshBefore {
				if outcome := refresher.Refresh(r.Context(), session.RefreshToken); !outcome.unavailable {
					state.session, state.sessionChanged = outcome.session, true
				}
			}
			if cookie, err := r.Cookie(OAuthCookie); err == nil {
				var flow oauthFlow
				if sealer.Open(OAuthCookie, cookie.Value, &flow) {
					state.flow = &flow
				}
			}
			if cookie, err := r.Cookie(LinkCookie); err == nil {
				var link socialLink
				if sealer.Open(LinkCookie, cookie.Value, &link) {
					state.link = &link
				}
			}
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(&cookieWriter{ResponseWriter: w, state: state, sealer: sealer},
				r.WithContext(context.WithValue(r.Context(), requestStateKey{}, state)))
		})
	}
}

// sameOrigin chống CSRF (spec §6.6): request ghi phải có Origin trùng origin của app shop; GET/HEAD đi qua.
func sameOrigin(origin string, reject func(w http.ResponseWriter, r *http.Request)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != origin {
				reject(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
