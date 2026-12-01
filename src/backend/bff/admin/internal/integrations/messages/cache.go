// Package messages giữ bản sao chuỗi giao diện và danh sách locale đang bật của service localization trong tiến trình BFF
// (spec §6.6): hết TTL thì hỏi lại bằng If-None-Match (304 rẻ), localization lỗi thì giữ bản cũ.
package messages

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"minibox/bff/admin/internal/clients/localization"
)

// DefaultLocale là locale mặc định và fallback cuối (spec §6.6).
const DefaultLocale = "vi"

// Locale là ngôn ngữ đang bật: mã BCP 47 và tên theo chính ngôn ngữ đó.
type Locale struct {
	Code string
	Name string
}

type messagesEntry struct {
	value    map[string]string
	etag     string
	loadedAt time.Time
}

// Cache là bản sao chuỗi giao diện theo (locale, namespace) và danh sách locale đang bật. Dùng chung an toàn giữa goroutine.
//
// ponytail: cache theo tiến trình, không gom các lần nạp đồng thời cùng khoá (173.130); bff-admin tự bỏ cache khi chính nó
// xuất bản (Forget), bản xuất bản từ nơi khác thấy sau TTL. Thêm consumer localization.MessagesPublished khi có nhiều instance.
type Cache struct {
	client *localization.ClientWithResponses
	ttl    time.Duration
	now    func() time.Time

	mutex          sync.Mutex
	messages       map[string]messagesEntry
	locales        []Locale
	localesExpires time.Time
}

// NewCache tạo cache gọi localization qua client, dùng bản đã nạp trong ttl trước khi hỏi lại.
func NewCache(client *localization.ClientWithResponses, ttl time.Duration, now func() time.Time) *Cache {
	return &Cache{client: client, ttl: ttl, now: now, messages: map[string]messagesEntry{}}
}

// Messages trả chuỗi đã xuất bản của (locale, namespace), đã áp chuỗi fallback phía localization; localization lỗi mà chưa có
// bản cũ thì trả bảng rỗng (giao diện hiện key/chuỗi mặc định).
func (cache *Cache) Messages(ctx context.Context, locale, namespace string) map[string]string {
	key := locale + "\n" + namespace
	cache.mutex.Lock()
	hit, ok := cache.messages[key]
	cache.mutex.Unlock()
	if ok && cache.now().Sub(hit.loadedAt) < cache.ttl {
		return hit.value
	}
	params := &localization.GetPublishedMessagesParams{}
	if ok && hit.etag != "" {
		params.IfNoneMatch = &hit.etag
	}
	response, err := cache.client.GetPublishedMessagesWithResponse(ctx, locale, namespace, params)
	switch {
	case err != nil:
		slog.WarnContext(ctx, "không nạp được chuỗi giao diện", "locale", locale, "namespace", namespace, "error", err)
	case response.StatusCode() == http.StatusNotModified && ok:
		hit.loadedAt = cache.now()
	case response.JSON200 != nil:
		hit = messagesEntry{value: response.JSON200.Messages, loadedAt: cache.now()}
		if response.Headers200 != nil && response.Headers200.ETag != nil {
			hit.etag = *response.Headers200.ETag
		}
		ok = true
	}
	if !ok {
		return map[string]string{}
	}
	cache.mutex.Lock()
	cache.messages[key] = hit
	cache.mutex.Unlock()
	return hit.value
}

// Locales trả các locale đang bật theo thứ tự của localization; localization lỗi mà chưa có bản cũ thì chỉ có vi.
func (cache *Cache) Locales(ctx context.Context) []Locale {
	cache.mutex.Lock()
	locales, fresh := cache.locales, cache.now().Before(cache.localesExpires)
	cache.mutex.Unlock()
	if fresh {
		return locales
	}
	response, err := cache.client.ListLocalesWithResponse(ctx)
	if err != nil || response.JSON200 == nil {
		slog.WarnContext(ctx, "không nạp được danh sách locale", "error", err)
	} else {
		locales = make([]Locale, 0, len(*response.JSON200))
		for _, locale := range *response.JSON200 {
			locales = append(locales, Locale{Code: locale.Code, Name: locale.Name})
		}
		cache.mutex.Lock()
		cache.locales, cache.localesExpires = locales, cache.now().Add(cache.ttl)
		cache.mutex.Unlock()
	}
	if len(locales) == 0 {
		return []Locale{{Code: DefaultLocale, Name: "Tiếng Việt"}}
	}
	return locales
}

// Forget bỏ cache namespace ở mọi locale (locale khác có thể rơi về locale vừa xuất bản) và danh sách locale.
func (cache *Cache) Forget(namespace string) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	for key := range cache.messages {
		if strings.HasSuffix(key, "\n"+namespace) {
			delete(cache.messages, key)
		}
	}
	cache.localesExpires = time.Time{}
}

// ForgetAll bỏ toàn bộ cache (đổi locale làm đổi danh sách và chuỗi fallback của mọi namespace).
func (cache *Cache) ForgetAll() {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	clear(cache.messages)
	cache.localesExpires = time.Time{}
}
