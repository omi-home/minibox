package query

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"minibox/pkg/authz"
	"minibox/services/localization/internal/app"
	"minibox/services/localization/internal/domain"
)

// PublishedMessageRow là một chuỗi đã xuất bản đọc từ DB.
type PublishedMessageRow struct {
	LocaleCode string
	Key        string
	Text       string
}

// UIMessageDTO là chuỗi giao diện cho màn quản trị; PublishedAt nil = chưa xuất bản (PublishedText khi đó vô nghĩa).
type UIMessageDTO struct {
	ID            string
	Namespace     string
	Key           string
	Locale        string
	DraftText     string
	PublishedText *string
	PublishedAt   *time.Time
	UpdatedAt     time.Time
	Version       int64
}

// MessageReader đọc chuỗi giao diện cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type MessageReader interface {
	// LocaleFallbacks trả mã → fallback (rỗng = vi) của mọi locale và tập locale đang bật.
	LocaleFallbacks(ctx context.Context) (fallbacks map[string]string, enabled map[string]bool, err error)
	// ListPublishedMessages trả mọi chuỗi đã xuất bản của namespace thuộc các localeCodes.
	ListPublishedMessages(ctx context.Context, namespace string, localeCodes []string) ([]PublishedMessageRow, error)
	// ListMessages trả chuỗi (nháp và công khai) của namespace, lọc theo localeCode nếu khác rỗng, sắp theo key rồi locale.
	ListMessages(ctx context.Context, namespace, localeCode string) ([]UIMessageDTO, error)
}

// PublishedMessages là chuỗi đã xuất bản của (Locale, Namespace) đã áp fallback; JSON của struct này là thân phản hồi công
// khai và là đầu vào tính ETag.
type PublishedMessages struct {
	Locale    string `json:"locale"`
	Namespace string `json:"namespace"`
	// Messages là key → nội dung; key thiếu ở Locale lấy từ locale fallback kế tiếp, cuối cùng là vi.
	Messages map[string]string `json:"messages"`
}

// Messages đọc chuỗi giao diện.
type Messages struct {
	reader MessageReader
}

// NewMessages ghép handler từ port đọc (gọi ở cmd/localization).
func NewMessages(reader MessageReader) *Messages {
	return &Messages{reader: reader}
}

// GetPublished trả chuỗi đã xuất bản của namespace theo locale (đã áp chuỗi fallback) kèm ETag mạnh (có dấu nháy) tính từ
// nội dung, để BFF cache và hỏi lại bằng If-None-Match. Công khai. Lỗi: domain.ErrMessageKeyInvalid (namespace sai dạng);
// domain.ErrLocaleNotFound khi locale không có hoặc đang tắt.
func (handler *Messages) GetPublished(ctx context.Context, locale, namespace string) (PublishedMessages, string, error) {
	if !domain.IsValidNamespace(namespace) {
		return PublishedMessages{}, "", domain.ErrMessageKeyInvalid
	}
	fallbacks, enabled, err := handler.reader.LocaleFallbacks(ctx)
	if err != nil {
		return PublishedMessages{}, "", err
	}
	if !enabled[locale] {
		return PublishedMessages{}, "", domain.ErrLocaleNotFound
	}
	// Vòng fallback bị chặn khi ghi (domain.ValidateFallback); nếu dữ liệu vẫn có vòng thì chỉ dùng locale đó rồi vi.
	chain, ok := domain.FallbackChain(locale, fallbacks)
	if !ok {
		chain = []string{locale, domain.DefaultLocale}
	}
	rows, err := handler.reader.ListPublishedMessages(ctx, namespace, chain)
	if err != nil {
		return PublishedMessages{}, "", err
	}
	// Mỗi key giữ bản dịch của locale đứng trước nhất trong chuỗi.
	rank := map[string]int{}
	result := PublishedMessages{Locale: locale, Namespace: namespace, Messages: map[string]string{}}
	for _, row := range rows {
		position := slices.Index(chain, row.LocaleCode)
		if current, seen := rank[row.Key]; position < 0 || seen && current <= position {
			continue
		}
		rank[row.Key], result.Messages[row.Key] = position, row.Text
	}
	// encoding/json sắp key của map nên cùng nội dung luôn cùng ETag.
	body, err := json.Marshal(result)
	if err != nil {
		return PublishedMessages{}, "", fmt.Errorf("localization: tính ETag: %w", err)
	}
	hash := sha256.Sum256(body)
	return result, `"` + hex.EncodeToString(hash[:16]) + `"`, nil
}

// List trả chuỗi của namespace cho màn quản trị bản dịch; localeCode rỗng = mọi locale. Lỗi: domain.ErrMessageKeyInvalid;
// authz.ErrForbidden nếu thiếu app.PermissionMessageManage.
func (handler *Messages) List(ctx context.Context, namespace, localeCode string) ([]UIMessageDTO, error) {
	if !domain.IsValidNamespace(namespace) {
		return nil, domain.ErrMessageKeyInvalid
	}
	if err := authz.Ensure(ctx, app.PermissionMessageManage, ""); err != nil {
		return nil, err
	}
	return handler.reader.ListMessages(ctx, namespace, localeCode)
}
