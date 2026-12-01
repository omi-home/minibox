package api

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"minibox/bff/shop/internal/integrations/messages"
	"minibox/pkg/apperr"
	"minibox/pkg/httpx"
)

// LocaleCookie là cookie ngôn ngữ khách đã chọn; ở shop chỉ dùng gợi ý đổi ngôn ngữ và dịch lỗi, không đổi nội dung của URL.
const LocaleCookie = "minibox_locale"

// messagesNamespace là namespace chuỗi giao diện của app shop.
const messagesNamespace = "shop"

// Lỗi của chính BFF; mã giữ như bản Next cũ để giao diện (dịch theo auth.error.<mã>) không đổi.
var (
	// ErrUnauthenticated: chưa đăng nhập, phiên đã hết, hoặc gọi bước MFA khi không có phiên chờ MFA.
	ErrUnauthenticated = apperr.New(apperr.Unauthorized, "unauthenticated", "Phiên đăng nhập đã hết. Vui lòng đăng nhập lại.")
	// ErrBadOrigin: request ghi không đến từ origin của app shop (CSRF).
	ErrBadOrigin = apperr.New(apperr.Forbidden, "bad_origin", "Yêu cầu không đến từ trang Minibox.")
	// ErrRequestInvalid: request lệch hợp đồng OpenAPI của BFF (kể cả thân quá maxRequestBody).
	ErrRequestInvalid = apperr.New(apperr.Validation, "request.invalid", "Dữ liệu gửi lên không hợp lệ.")
	// ErrOAuthState: không có (hoặc hết hạn) luồng OAuth/yêu cầu liên kết khớp request.
	ErrOAuthState = apperr.New(apperr.Validation, "oauth_state", "Phiên đăng nhập đã hết hạn. Vui lòng thử lại.")
	// ErrNotFound: provider chưa bật, hoặc trang provider giả khi không bật SHOP_OAUTH_FAKE.
	ErrNotFound = apperr.New(apperr.NotFound, "not_found", "Không tìm thấy.")
	// ErrBadRedirect: redirect_uri của provider giả không thuộc callback của shop (chống open redirect).
	ErrBadRedirect = apperr.New(apperr.Validation, "bad_redirect", "Địa chỉ chuyển về không hợp lệ.")
	// ErrServiceUnavailable: service phía sau lỗi hoặc không gọi được.
	ErrServiceUnavailable = errors.New("api: service phía sau không trả lời được")
)

// upstreamError đổi lỗi service trả về (mã HTTP + ProblemDetails) thành *apperr.Error giữ nguyên mã và loại, để BFF trả cùng
// mã HTTP; 5xx hoặc mã lạ thành lỗi hạ tầng (500, không lộ chi tiết).
func upstreamError(status int, code, detail string) error {
	kinds := map[int]apperr.Kind{
		http.StatusBadRequest: apperr.Validation, http.StatusUnauthorized: apperr.Unauthorized, http.StatusForbidden: apperr.Forbidden,
		http.StatusNotFound: apperr.NotFound, http.StatusConflict: apperr.Conflict, http.StatusUnprocessableEntity: apperr.Failure,
	}
	kind, ok := kinds[status]
	if !ok {
		return fmt.Errorf("%w: mã %d", ErrServiceUnavailable, status)
	}
	return apperr.New(kind, cmp.Or(code, strings.ToLower(http.StatusText(status))), detail)
}

// resolveLocale chọn locale theo spec §6.6: urlLocale → localeCookie → acceptLanguage (q giảm dần, en-US khớp en) → vi; chỉ
// nhận locale trong enabled, trả mã đúng như localization khai.
func resolveLocale(urlLocale, localeCookie, acceptLanguage string, enabled []messages.Locale) string {
	byLower := map[string]string{}
	for _, locale := range enabled {
		byLower[strings.ToLower(locale.Code)] = locale.Code
	}
	pick := func(code string) (string, bool) {
		found, ok := byLower[strings.ToLower(strings.TrimSpace(code))]
		return found, ok
	}
	for _, explicit := range []string{urlLocale, localeCookie} {
		if code, ok := pick(explicit); ok {
			return code
		}
	}
	type candidate struct {
		tag     string
		quality float64
	}
	var candidates []candidate
	for part := range strings.SplitSeq(acceptLanguage, ",") {
		tag, parameters, _ := strings.Cut(part, ";")
		quality := 1.0
		if value, ok := strings.CutPrefix(strings.TrimSpace(parameters), "q="); ok {
			parsed, err := strconv.ParseFloat(value, 64)
			if err != nil {
				parsed = 0
			}
			quality = parsed
		}
		if tag = strings.TrimSpace(tag); tag != "" && tag != "*" && quality > 0 {
			candidates = append(candidates, candidate{tag: tag, quality: quality})
		}
	}
	slices.SortStableFunc(candidates, func(left, right candidate) int { return cmp.Compare(right.quality, left.quality) })
	for _, candidate := range candidates {
		if code, ok := pick(candidate.tag); ok {
			return code
		}
		if language, _, _ := strings.Cut(candidate.tag, "-"); language != candidate.tag {
			if code, ok := pick(language); ok {
				return code
			}
		}
	}
	return messages.DefaultLocale
}

// writeProblem ghi err dạng RFC 9457 qua httpx, detail dịch theo locale của request bằng chuỗi auth.error.<mã> (namespace shop,
// thiếu thì giữ câu của service). Chi tiết kỹ thuật (validator, link token) không tới trình duyệt. Cookie phiên chỉ bị xoá
// bởi handler khi chính phiên bị identity từ chối, không phải mọi 401 (sai mật khẩu không đăng xuất, 595.43).
func (server *Server) writeProblem(w http.ResponseWriter, r *http.Request, err error) {
	var appError *apperr.Error
	if errors.As(err, &appError) {
		translated := *appError
		localeCookie := ""
		if cookie, err := r.Cookie(LocaleCookie); err == nil {
			localeCookie = cookie.Value
		}
		locale := resolveLocale("", localeCookie, r.Header.Get("Accept-Language"), server.messages.Locales(r.Context()))
		if text, ok := server.messages.Messages(r.Context(), locale, messagesNamespace)["auth.error."+appError.Code]; ok && text != "" {
			translated.Detail = text
		}
		translated.Details = nil
		err = &translated
	}
	httpx.WriteProblem(w, r, err)
}
