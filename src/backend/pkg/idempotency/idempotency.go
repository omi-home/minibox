// Package idempotency là middleware Idempotency-Key cho route ghi (spec §2.4, §5.3): bấm lặp/retry nhận lại kết quả lần đầu,
// không tạo bản ghi trùng.
//
// Khoá được giữ chỗ (INSERT … ON CONFLICT DO NOTHING vào idempotency_key) trong transaction của UnitOfWork mà handler
// dùng chung, nên request trùng đến song song bị chặn ở khoá chính tới khi request đầu commit, rồi nhận đúng response
// đã lưu. Handler trả lỗi (≥ 400) thì transaction rollback: khoá được nhả, gửi lại sẽ chạy lại.
// Route nào cần thì bọc middleware; route không bọc (đăng nhập, webhook) là opt-out tường minh.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"unicode"
	"unicode/utf8"

	"minibox/pkg/apperr"
	"minibox/pkg/currentuser"
	"minibox/pkg/httpx"
	"minibox/pkg/uow"
)

// HeaderName là tên header chứa khoá.
const HeaderName = "Idempotency-Key"

// MaxBodyBytes là kích thước body tối đa của route có idempotency (body được đọc hết để băm).
const MaxBodyBytes = 1 << 20

// Lỗi trả về; mã ổn định (BFF dựa vào).
var (
	ErrInvalidKey   = apperr.New(apperr.Validation, "Idempotency.InvalidKey", "Idempotency-Key phải dài 16–128 ký tự, không khoảng trắng.")
	ErrKeyReused    = apperr.New(apperr.Conflict, "Idempotency.KeyReused", "Idempotency-Key đã dùng cho một yêu cầu khác.")
	ErrBodyTooLarge = apperr.New(apperr.Validation, "Idempotency.BodyTooLarge", "Nội dung yêu cầu quá lớn.")
)

// IsValidKey cho biết key dài 16–128 ký tự và không có khoảng trắng hay ký tự điều khiển.
func IsValidKey(key string) bool {
	if length := utf8.RuneCountInString(key); length < 16 || length > 128 {
		return false
	}
	for _, character := range key {
		if unicode.IsSpace(character) || unicode.IsControl(character) {
			return false
		}
	}
	return true
}

// savedResponse là response lưu ở cột response (jsonb). Handler của route idempotent không được trả PII trong body
// (thường chỉ trả id), vì bản lưu giữ nguyên body.
type savedResponse struct {
	Status      int    `json:"status"`
	ContentType string `json:"content_type,omitempty"`
	Body        []byte `json:"body,omitempty"`
}

// errHandlerFailed báo UnitOfWork rollback khi handler trả lỗi; response lỗi vẫn được gửi cho client.
var errHandlerFailed = errors.New("idempotency: handler trả lỗi")

// Middleware bọc route ghi; unitOfWork phải là UnitOfWork mà handler dùng (handler gọi unitOfWork.Do sẽ chạy trong
// cùng transaction với khoá). Thiếu/sai header → 400 ErrInvalidKey; body quá MaxBodyBytes → 400 ErrBodyTooLarge;
// cùng khoá khác nội dung (method, URL, body) → 409 ErrKeyReused; cùng khoá cùng nội dung → trả lại status và body
// đã lưu kèm header Idempotent-Replayed: true. Khoá lưu theo người gọi (rỗng nếu ẩn danh) + mẫu route + header.
func Middleware(unitOfWork *uow.UnitOfWork) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientKey := r.Header.Get(HeaderName)
			if !IsValidKey(clientKey) {
				httpx.WriteProblem(w, r, ErrInvalidKey)
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
			if err != nil {
				httpx.WriteProblem(w, r, ErrBodyTooLarge)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			storageKey, requestHash := keyAndHash(r, clientKey, body)

			var response savedResponse
			replayed := false
			err = unitOfWork.Do(r.Context(), func(ctx context.Context) error {
				previous, found, err := reserve(ctx, storageKey, requestHash)
				if err != nil || found {
					response, replayed = previous, found
					return err
				}
				response = record(func(recorder http.ResponseWriter) { next.ServeHTTP(recorder, r.WithContext(ctx)) })
				if response.Status >= http.StatusBadRequest {
					return errHandlerFailed
				}
				return save(ctx, storageKey, response)
			})
			if err != nil && !errors.Is(err, errHandlerFailed) {
				httpx.WriteProblem(w, r, err)
				return
			}
			if replayed {
				w.Header().Set("Idempotent-Replayed", "true")
			}
			if response.ContentType != "" {
				w.Header().Set("Content-Type", response.ContentType)
			}
			w.WriteHeader(response.Status)
			_, _ = w.Write(response.Body)
		})
	}
}

// keyAndHash trả khoá lưu (người gọi | mẫu route | khoá client) và băm SHA-256 nội dung request (method, URL, body).
func keyAndHash(r *http.Request, clientKey string, body []byte) (storageKey, requestHash string) {
	userID := ""
	if user, ok := currentuser.From(r.Context()); ok {
		userID = user.ID
	}
	routePattern := r.Pattern
	if routePattern == "" {
		routePattern = r.Method + " " + r.URL.Path
	}
	hasher := sha256.New()
	hasher.Write([]byte(r.Method + "\n" + r.URL.RequestURI() + "\n"))
	hasher.Write(body)
	return userID + "|" + routePattern + "|" + clientKey, hex.EncodeToString(hasher.Sum(nil))
}

// reserve giữ chỗ storageKey trong transaction của ctx. Khoá đã có: found = true và trả response đã lưu,
// hoặc ErrKeyReused nếu nội dung request khác lần đầu.
func reserve(ctx context.Context, storageKey, requestHash string) (previous savedResponse, found bool, err error) {
	tx, ok := uow.Tx(ctx)
	if !ok {
		return previous, false, errors.New("idempotency: thiếu transaction")
	}
	result, err := tx.Exec(ctx, "INSERT INTO idempotency_key (key, request_hash) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING", storageKey, requestHash)
	if err != nil {
		return previous, false, fmt.Errorf("idempotency: giữ chỗ khoá: %w", err)
	}
	if result.RowsAffected() == 1 {
		return previous, false, nil
	}
	var firstRequestHash string
	var responseJSON []byte
	if err := tx.QueryRow(ctx, "SELECT request_hash, response FROM idempotency_key WHERE key = $1", storageKey).Scan(&firstRequestHash, &responseJSON); err != nil {
		return previous, false, fmt.Errorf("idempotency: đọc khoá: %w", err)
	}
	if firstRequestHash != requestHash || json.Unmarshal(responseJSON, &previous) != nil || previous.Status == 0 {
		return savedResponse{}, false, ErrKeyReused
	}
	return previous, true, nil
}

// save lưu response thành công của storageKey trong transaction của ctx.
func save(ctx context.Context, storageKey string, response savedResponse) error {
	tx, _ := uow.Tx(ctx)
	responseJSON, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE idempotency_key SET response = $2 WHERE key = $1", storageKey, responseJSON); err != nil {
		return fmt.Errorf("idempotency: lưu response: %w", err)
	}
	return nil
}

// record chạy handle với một ResponseWriter đệm và trả response nó ghi (status mặc định 200).
func record(handle func(http.ResponseWriter)) savedResponse {
	buffer := &bufferedResponse{header: http.Header{}}
	handle(buffer)
	status := buffer.status
	if status == 0 {
		status = http.StatusOK
	}
	return savedResponse{Status: status, ContentType: buffer.header.Get("Content-Type"), Body: buffer.body.Bytes()}
}

// bufferedResponse giữ response của handler tới khi transaction có kết quả.
type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (buffer *bufferedResponse) Header() http.Header { return buffer.header }

func (buffer *bufferedResponse) Write(data []byte) (int, error) { return buffer.body.Write(data) }

func (buffer *bufferedResponse) WriteHeader(status int) {
	if buffer.status == 0 {
		buffer.status = status
	}
}
