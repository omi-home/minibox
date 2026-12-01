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

// SessionCookie là tên cookie phiên; tiền tố __Host- buộc Secure, Path=/, không Domain (cookie riêng của app admin).
const SessionCookie = "__Host-minibox_admin"

// refreshBefore: access token còn ít hơn chừng này thì làm mới trước khi gọi service.
const refreshBefore = 30 * time.Second

// refreshResultRetention: giữ kết quả làm mới cho request đến muộn còn mang cookie cũ, vì identity coi refresh token đã xoay
// bị dùng lại là bị đánh cắp và thu hồi cả phiên (173.57).
const refreshResultRetention = 30 * time.Second

// Session là cặp token identity trả về; chỉ nằm phía BFF, trình duyệt giữ bản mã hoá trong cookie.
type Session struct {
	AccessToken           string    `json:"accessToken"`
	AccessTokenExpiresAt  time.Time `json:"accessTokenExpiresAt"`
	RefreshToken          string    `json:"refreshToken"`
	RefreshTokenExpiresAt time.Time `json:"refreshTokenExpiresAt"`
	AuthMethods           []string  `json:"authMethods"`
}

// hasMFA báo phiên đã qua yếu tố thứ hai.
func (session *Session) hasMFA() bool { return slices.Contains(session.AuthMethods, "mfa") }

// SessionSealer mã hoá/giải mã cookie phiên bằng AES-256-GCM, AAD là tên cookie. Bố cục giá trị cookie (base64url):
// nonce 12 byte | tag 16 byte | bản mã, giống bản Next cũ để cookie đang dùng không mất khi chuyển sang BFF Go.
type SessionSealer struct {
	aead cipher.AEAD
}

// NewSessionSealer tạo sealer từ khoá 32 byte (ADMIN_SESSION_KEY).
func NewSessionSealer(key []byte) (*SessionSealer, error) {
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
	return &SessionSealer{aead: aead}, nil
}

// Seal mã hoá session thành giá trị cookie.
func (sealer *SessionSealer) Seal(session Session) (string, error) {
	plaintext, err := json.Marshal(session)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, sealer.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := sealer.aead.Seal(nil, nonce, plaintext, []byte(SessionCookie))
	ciphertext, tag := sealed[:len(sealed)-sealer.aead.Overhead()], sealed[len(sealed)-sealer.aead.Overhead():]
	return base64.RawURLEncoding.EncodeToString(slices.Concat(nonce, tag, ciphertext)), nil
}

// Unseal giải mã value; trả nil nếu rỗng, bị sửa, sai khoá hoặc refresh token đã hết hạn lúc now (cookie lộ không dùng lại
// được sau khi phiên hết hạn, 173.171).
func (sealer *SessionSealer) Unseal(value string, now time.Time) *Session {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	nonceSize, tagSize := sealer.aead.NonceSize(), sealer.aead.Overhead()
	if err != nil || len(raw) < nonceSize+tagSize {
		return nil
	}
	nonce, tag, ciphertext := raw[:nonceSize], raw[nonceSize:nonceSize+tagSize], raw[nonceSize+tagSize:]
	plaintext, err := sealer.aead.Open(nil, nonce, slices.Concat(ciphertext, tag), []byte(SessionCookie))
	if err != nil {
		return nil
	}
	var session Session
	if json.Unmarshal(plaintext, &session) != nil || !now.Before(session.RefreshTokenExpiresAt) {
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
// ponytail: gom trong một tiến trình; chạy nhiều instance bff-admin thì cần sticky session hoặc khoá chung (173.172).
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

// sessionState là phiên của một request; handler thay/xoá phiên, cookieWriter ghi Set-Cookie trước khi gửi header.
type sessionState struct {
	session *Session
	changed bool
}

type sessionStateKey struct{}

func stateFrom(ctx context.Context) *sessionState {
	state, ok := ctx.Value(sessionStateKey{}).(*sessionState)
	if !ok {
		return &sessionState{}
	}
	return state
}

// currentSession trả phiên của request (đã làm mới), nil nếu chưa đăng nhập.
func currentSession(ctx context.Context) *Session { return stateFrom(ctx).session }

// replaceSession đặt phiên mới cho request; response mang cookie mới.
func replaceSession(ctx context.Context, session *Session) {
	state := stateFrom(ctx)
	state.session, state.changed = session, true
}

// clearSession bỏ phiên của request; response xoá cookie.
func clearSession(ctx context.Context) { replaceSession(ctx, nil) }

// cookieWriter ghi Set-Cookie theo sessionState ngay trước header đầu tiên.
type cookieWriter struct {
	http.ResponseWriter
	state   *sessionState
	sealer  *SessionSealer
	written bool
}

func (writer *cookieWriter) WriteHeader(status int) {
	if !writer.written {
		writer.written = true
		if writer.state.changed {
			writer.setCookie()
		}
	}
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *cookieWriter) Write(body []byte) (int, error) {
	if !writer.written {
		writer.WriteHeader(http.StatusOK)
	}
	return writer.ResponseWriter.Write(body)
}

func (writer *cookieWriter) setCookie() {
	cookie := &http.Cookie{Name: SessionCookie, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: -1}
	if session := writer.state.session; session != nil {
		value, err := writer.sealer.Seal(*session)
		if err != nil {
			return
		}
		cookie.Value, cookie.MaxAge, cookie.Expires = value, 0, session.RefreshTokenExpiresAt
	}
	writer.Header().Add("Cache-Control", "no-store")
	http.SetCookie(writer.ResponseWriter, cookie)
}

// sessions đọc cookie phiên, làm mới access token sắp hết hạn (identity từ chối → bỏ phiên; identity tạm lỗi → giữ phiên cũ,
// không đăng xuất oan, 208.1), đặt sessionState vào ctx và bọc ResponseWriter để ghi cookie khi phiên đổi.
func sessions(sealer *SessionSealer, refresher *sessionRefresher, now func() time.Time) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			state := &sessionState{}
			if cookie, err := r.Cookie(SessionCookie); err == nil {
				state.session = sealer.Unseal(cookie.Value, now())
				state.changed = state.session == nil // cookie hỏng/hết hạn: xoá
			}
			if session := state.session; session != nil && session.AccessTokenExpiresAt.Sub(now()) < refreshBefore {
				if outcome := refresher.Refresh(r.Context(), session.RefreshToken); !outcome.unavailable {
					state.session, state.changed = outcome.session, true
				}
			}
			next.ServeHTTP(&cookieWriter{ResponseWriter: w, state: state, sealer: sealer},
				r.WithContext(context.WithValue(r.Context(), sessionStateKey{}, state)))
		})
	}
}

// sameOrigin chống CSRF (spec §6.6): request ghi phải có Origin trùng origin của app admin; GET/HEAD đi qua.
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
