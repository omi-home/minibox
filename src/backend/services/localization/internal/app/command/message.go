package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"minibox/pkg/audit"
	"minibox/pkg/authz"
	"minibox/services/localization/contracts"
	"minibox/services/localization/internal/app"
	"minibox/services/localization/internal/domain"
)

// SaveMessageDraftInput là dữ liệu tạo hoặc sửa bản nháp của một chuỗi. Version là phiên bản client đã đọc khi sửa chuỗi
// đã có; nil khi tạo mới.
type SaveMessageDraftInput struct {
	Namespace string
	Key       string
	Locale    string
	Text      string
	Version   *int64
}

// Validate chặn khoá sai dạng và nội dung rỗng/quá dài trước khi mở transaction.
// Lỗi: domain.ErrMessageKeyInvalid, domain.ErrMessageTextInvalid.
func (input SaveMessageDraftInput) Validate() error {
	if !domain.IsValidNamespace(input.Namespace) || !domain.IsValidKey(input.Key) {
		return domain.ErrMessageKeyInvalid
	}
	if !domain.IsValidMessageText(input.Text) {
		return domain.ErrMessageTextInvalid
	}
	return nil
}

// messageAudit là payload audit UiMessageDraftSaved/UiMessagePublished (Text là nội dung nháp/đã xuất bản).
type messageAudit struct {
	Namespace  string `json:"namespace"`
	Key        string `json:"key"`
	LocaleCode string `json:"localeCode"`
	Text       string `json:"text"`
}

// SaveMessageDraft tạo hoặc sửa bản nháp; bản công khai chỉ đổi khi xuất bản. Ghi audit UiMessageDraftSaved.
type SaveMessageDraft struct {
	unitOfWork app.UnitOfWork
	messages   app.UIMessageRepository
	locales    app.LocaleRepository
}

// NewSaveMessageDraft ghép handler từ các port (gọi ở cmd/localization).
func NewSaveMessageDraft(unitOfWork app.UnitOfWork, messages app.UIMessageRepository, locales app.LocaleRepository) *SaveMessageDraft {
	return &SaveMessageDraft{unitOfWork: unitOfWork, messages: messages, locales: locales}
}

// Handle lưu bản nháp. Locale phải tồn tại (có thể đang tắt để chuẩn bị trước). Lỗi: lỗi của Validate; authz.ErrForbidden
// nếu thiếu app.PermissionMessageManage; domain.ErrMessageVersionRequired (chuỗi đã có mà không gửi version, hoặc tạo trùng
// song song); domain.ErrMessageNotFound (gửi version cho chuỗi chưa có); domain.ErrLocaleNotFound; domain.ErrVersionConflict.
func (handler *SaveMessageDraft) Handle(ctx context.Context, input SaveMessageDraftInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionMessageManage, ""); err != nil {
		return err
	}
	now := time.Now().UTC()
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		message, err := handler.messages.FindForUpdate(ctx, input.Namespace, input.Key, input.Locale)
		switch {
		case err == nil:
			if input.Version == nil {
				return domain.ErrMessageVersionRequired
			}
			if err := message.Edit(input.Text, now); err != nil {
				return err
			}
			if message.Version() != *input.Version {
				return domain.ErrVersionConflict
			}
			if err := handler.messages.Update(ctx, message); err != nil {
				return err
			}
		case errors.Is(err, domain.ErrMessageNotFound):
			if input.Version != nil {
				return domain.ErrMessageNotFound
			}
			if message, err = handler.newMessage(ctx, input, now); err != nil {
				return err
			}
		default:
			return err
		}
		return audit.Write(ctx, audit.Entry{Action: "UiMessageDraftSaved", AggregateType: "UiMessage", AggregateID: message.ID(),
			Payload: messageAudit{Namespace: message.Namespace(), Key: message.Key(), LocaleCode: message.LocaleCode(), Text: message.DraftText()}})
	})
}

// newMessage tạo và lưu chuỗi mới sau khi kiểm locale tồn tại.
func (handler *SaveMessageDraft) newMessage(ctx context.Context, input SaveMessageDraftInput, now time.Time) (*domain.UIMessage, error) {
	exists, err := handler.locales.Exists(ctx, input.Locale)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, domain.ErrLocaleNotFound
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("localization: sinh id: %w", err)
	}
	message, err := domain.NewUIMessage(id.String(), input.Namespace, input.Key, input.Locale, input.Text, now)
	if err != nil {
		return nil, err
	}
	return message, handler.messages.Add(ctx, message)
}

// PublishMessagesInput là (namespace, locale) cần xuất bản.
type PublishMessagesInput struct {
	Namespace string
	Locale    string
}

// Validate chặn namespace sai dạng. Lỗi: domain.ErrMessageKeyInvalid.
func (input PublishMessagesInput) Validate() error {
	if !domain.IsValidNamespace(input.Namespace) {
		return domain.ErrMessageKeyInvalid
	}
	return nil
}

// PublishMessages xuất bản mọi bản nháp đang chờ của (namespace, locale) trong một transaction: mỗi chuỗi một dòng audit
// UiMessagePublished, cả lô một contracts.MessagesPublishedV1 qua outbox.
type PublishMessages struct {
	unitOfWork app.UnitOfWork
	messages   app.UIMessageRepository
	events     app.EventPublisher
}

// NewPublishMessages ghép handler từ các port (gọi ở cmd/localization).
func NewPublishMessages(unitOfWork app.UnitOfWork, messages app.UIMessageRepository, events app.EventPublisher) *PublishMessages {
	return &PublishMessages{unitOfWork: unitOfWork, messages: messages, events: events}
}

// Handle xuất bản và trả số chuỗi vừa xuất bản (0 nếu không có gì mới, khi đó không phát sự kiện). Chuỗi chờ được khoá nên
// lệnh sửa nháp song song chờ tới khi xuất bản xong. Lỗi: lỗi của Validate; authz.ErrForbidden nếu thiếu
// app.PermissionMessagePublish.
func (handler *PublishMessages) Handle(ctx context.Context, input PublishMessagesInput) (int, error) {
	if err := input.Validate(); err != nil {
		return 0, err
	}
	if err := authz.Ensure(ctx, app.PermissionMessagePublish, ""); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	var published int
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		pending, err := handler.messages.ListPendingForUpdate(ctx, input.Namespace, input.Locale)
		if err != nil {
			return err
		}
		keys := make([]string, 0, len(pending))
		for _, message := range pending {
			if !message.Publish(now) {
				continue
			}
			if err := handler.messages.Update(ctx, message); err != nil {
				return err
			}
			if err := audit.Write(ctx, audit.Entry{Action: "UiMessagePublished", AggregateType: "UiMessage", AggregateID: message.ID(),
				Payload: messageAudit{Namespace: message.Namespace(), Key: message.Key(), LocaleCode: message.LocaleCode(), Text: message.PublishedText()}}); err != nil {
				return err
			}
			keys = append(keys, message.Key())
		}
		published = len(keys)
		if published == 0 {
			return nil
		}
		return handler.events.Publish(ctx, contracts.MessagesPublishedType,
			contracts.MessagesPublishedV1{Locale: input.Locale, Namespace: input.Namespace, Keys: keys})
	})
	if err != nil {
		return 0, err
	}
	return published, nil
}
