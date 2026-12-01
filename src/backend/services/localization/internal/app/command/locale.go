// Package command chứa các lệnh đổi trạng thái của service localization: input + Validate() (nếu cần) + handler.
// Handler: Validate → authz.Ensure → UnitOfWork.Do(tải/tạo aggregate → method domain → lưu + outbox + audit).
package command

import (
	"context"

	"minibox/pkg/audit"
	"minibox/pkg/authz"
	"minibox/services/localization/contracts"
	"minibox/services/localization/internal/app"
	"minibox/services/localization/internal/domain"
)

// CreateLocaleInput là dữ liệu thêm ngôn ngữ; FallbackCode rỗng = rơi về vi.
type CreateLocaleInput struct {
	Code         string
	Name         string
	SortOrder    int32
	FallbackCode string
}

// UpdateLocaleInput là dữ liệu sửa ngôn ngữ; Version là phiên bản client đã đọc (optimistic concurrency).
type UpdateLocaleInput struct {
	Code         string
	Name         string
	Enabled      bool
	SortOrder    int32
	FallbackCode string
	Version      int64
}

// CreateLocale thêm ngôn ngữ (ở trạng thái tắt) và UpdateLocale sửa ngôn ngữ; cả hai kiểm fallback tồn tại và không vòng
// dưới khoá LockFallbacks, phát contracts.LocaleChangedV1 và ghi audit LocaleChanged trong cùng transaction.
type CreateLocale struct {
	unitOfWork app.UnitOfWork
	locales    app.LocaleRepository
	events     app.EventPublisher
}

// NewCreateLocale ghép handler từ các port (gọi ở cmd/localization).
func NewCreateLocale(unitOfWork app.UnitOfWork, locales app.LocaleRepository, events app.EventPublisher) *CreateLocale {
	return &CreateLocale{unitOfWork: unitOfWork, locales: locales, events: events}
}

// Handle thêm ngôn ngữ. Lỗi: authz.ErrForbidden nếu thiếu app.PermissionLocaleManage; lỗi dạng dữ liệu của domain.NewLocale;
// domain.ErrLocaleExists, domain.ErrLocaleFallbackNotFound, domain.ErrLocaleFallbackCycle.
func (handler *CreateLocale) Handle(ctx context.Context, input CreateLocaleInput) error {
	if err := authz.Ensure(ctx, app.PermissionLocaleManage, ""); err != nil {
		return err
	}
	locale, err := domain.NewLocale(input.Code, input.Name, input.SortOrder, input.FallbackCode)
	if err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		fallbacks, err := handler.locales.LockFallbacks(ctx)
		if err != nil {
			return err
		}
		if _, exists := fallbacks[locale.Code()]; exists {
			return domain.ErrLocaleExists
		}
		if err := domain.ValidateFallback(locale.Code(), locale.FallbackCode(), fallbacks); err != nil {
			return err
		}
		if err := handler.locales.Add(ctx, locale); err != nil {
			return err
		}
		return publishLocaleChanged(ctx, handler.events, locale)
	})
}

// UpdateLocale sửa ngôn ngữ đã có (xem CreateLocale).
type UpdateLocale struct {
	unitOfWork app.UnitOfWork
	locales    app.LocaleRepository
	events     app.EventPublisher
}

// NewUpdateLocale ghép handler từ các port (gọi ở cmd/localization).
func NewUpdateLocale(unitOfWork app.UnitOfWork, locales app.LocaleRepository, events app.EventPublisher) *UpdateLocale {
	return &UpdateLocale{unitOfWork: unitOfWork, locales: locales, events: events}
}

// Handle sửa ngôn ngữ. Lỗi: domain.ErrLocaleNotFound; authz.ErrForbidden; lỗi của Locale.Update (gồm
// domain.ErrDefaultLocaleLocked); domain.ErrLocaleFallbackNotFound, domain.ErrLocaleFallbackCycle; domain.ErrVersionConflict
// khi Version khác bản trong DB (kiểm sau dữ liệu, để lỗi nghiệp vụ được báo trước).
func (handler *UpdateLocale) Handle(ctx context.Context, input UpdateLocaleInput) error {
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		fallbacks, err := handler.locales.LockFallbacks(ctx)
		if err != nil {
			return err
		}
		locale, err := handler.locales.GetForUpdate(ctx, input.Code)
		if err != nil {
			return err
		}
		// Locale không có phạm vi dữ liệu nên chỉ quyền toàn cục.
		if err := authz.Ensure(ctx, app.PermissionLocaleManage, ""); err != nil {
			return err
		}
		if err := locale.Update(input.Name, input.Enabled, input.SortOrder, input.FallbackCode); err != nil {
			return err
		}
		if err := domain.ValidateFallback(locale.Code(), locale.FallbackCode(), fallbacks); err != nil {
			return err
		}
		if locale.Version() != input.Version {
			return domain.ErrVersionConflict
		}
		if err := handler.locales.Update(ctx, locale); err != nil {
			return err
		}
		return publishLocaleChanged(ctx, handler.events, locale)
	})
}

// publishLocaleChanged ghi contracts.LocaleChangedV1 vào outbox và audit LocaleChanged cho locale vừa lưu.
func publishLocaleChanged(ctx context.Context, events app.EventPublisher, locale *domain.Locale) error {
	event := contracts.LocaleChangedV1{Code: locale.Code(), Name: locale.Name(), Enabled: locale.Enabled(), SortOrder: locale.SortOrder()}
	if fallbackCode := locale.FallbackCode(); fallbackCode != "" {
		event.FallbackCode = &fallbackCode
	}
	if err := events.Publish(ctx, contracts.LocaleChangedType, event); err != nil {
		return err
	}
	return audit.Write(ctx, audit.Entry{Action: "LocaleChanged", AggregateType: "Locale", AggregateID: locale.Code(), Payload: event})
}
