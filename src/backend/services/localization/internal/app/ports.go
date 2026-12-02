// Package app là tầng ứng dụng của service localization: command/ (đổi trạng thái qua aggregate + UnitOfWork) và query/
// (đọc chiếu thẳng DTO). Gói này khai port do app cần; tầng store cài đặt. Không pgx/HTTP/JWT trong chữ ký (spec §5.1).
package app

import (
	"context"

	"minibox/services/localization/internal/domain"
)

// Quyền của service localization (seed ở services/identity/database, migration 0012); kiểm trên route bằng authz.Permission
// và trong handler bằng authz.Ensure.
const (
	// PermissionMessageManage: xem và sửa bản nháp chuỗi giao diện.
	PermissionMessageManage = "localization.message.manage"
	// PermissionMessagePublish: xuất bản chuỗi giao diện.
	PermissionMessagePublish = "localization.message.publish"
	// PermissionLocaleManage: thêm, sửa, bật/tắt ngôn ngữ.
	PermissionLocaleManage = "localization.locale.manage"
)

// UnitOfWork chạy work trong một transaction (uow.UnitOfWork thoả); repository, outbox và audit trong work dùng chung
// transaction qua ctx, commit một lần khi work trả nil.
type UnitOfWork interface {
	Do(ctx context.Context, work func(ctx context.Context) error) error
}

// LocaleRepository lưu aggregate Locale; mọi method chạy trong UnitOfWork.Do.
type LocaleRepository interface {
	// LockFallbacks khoá tuần tự mọi thay đổi fallback tới hết transaction rồi trả fallback hiện tại của mọi locale
	// (mã → fallback, rỗng = vi). Khoá để hai lệnh song song (ja → ko và ko → ja) không cùng lọt kiểm vòng.
	LockFallbacks(ctx context.Context) (map[string]string, error)
	// GetForUpdate tải và khoá locale tới hết transaction; trả domain.ErrLocaleNotFound nếu không có.
	GetForUpdate(ctx context.Context, code string) (*domain.Locale, error)
	// Exists báo có locale code (kể cả đang tắt).
	Exists(ctx context.Context, code string) (bool, error)
	// Add lưu locale mới.
	Add(ctx context.Context, locale *domain.Locale) error
	// Update lưu locale đã tải nếu version trong DB vẫn bằng locale.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, locale *domain.Locale) error
}

// UIMessageRepository lưu aggregate UIMessage; mọi method chạy trong UnitOfWork.Do.
type UIMessageRepository interface {
	// FindForUpdate tải và khoá chuỗi theo khoá tự nhiên; trả domain.ErrMessageNotFound nếu không có.
	FindForUpdate(ctx context.Context, namespace, key, localeCode string) (*domain.UIMessage, error)
	// ListPendingForUpdate tải và khoá các chuỗi có bản nháp chưa xuất bản của (namespace, localeCode), sắp theo key.
	ListPendingForUpdate(ctx context.Context, namespace, localeCode string) ([]*domain.UIMessage, error)
	// Add lưu chuỗi mới; trùng (namespace, key, locale) do lệnh song song → domain.ErrMessageVersionRequired.
	Add(ctx context.Context, message *domain.UIMessage) error
	// Update lưu chuỗi đã tải nếu version trong DB vẫn bằng message.Version(), nếu không trả domain.ErrVersionConflict.
	Update(ctx context.Context, message *domain.UIMessage) error
}

// EventPublisher ghi sự kiện tích hợp (struct trong contracts) để gửi sau khi transaction commit (outbox).
type EventPublisher interface {
	Publish(ctx context.Context, messageType string, event any) error
}
