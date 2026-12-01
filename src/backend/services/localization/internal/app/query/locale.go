// Package query chứa các truy vấn của service localization: input + DTO + handler, đọc qua port chiếu thẳng DTO (không
// dựng aggregate, không mở transaction). Truy vấn công khai (locale bật, tiền tệ, chuỗi đã xuất bản) không đòi quyền.
package query

import (
	"context"
	"time"

	"minibox/pkg/authz"
	"minibox/services/localization/internal/app"
)

// LocaleDTO là locale đang bật trả cho client; FallbackCode rỗng = rơi về vi.
type LocaleDTO struct {
	Code         string
	Name         string
	FallbackCode string
}

// LocaleAdminDTO là locale đầy đủ cho màn quản trị; Version gửi lại khi sửa.
type LocaleAdminDTO struct {
	Code         string
	Name         string
	Enabled      bool
	SortOrder    int32
	FallbackCode string
	Version      int64
}

// CurrencyDTO là tiền tệ hiển thị đang bật kèm tỷ giá hiện hành (chỉ để hiển thị giá quy đổi ước tính, giao dịch luôn VND).
type CurrencyDTO struct {
	Code      string
	Name      string
	Symbol    string
	MinorUnit int32
	// VndPerUnit là số đồng cho 1 đơn vị (VND = 1); nil khi chưa có tỷ giá hiệu lực, client không hiện quy đổi.
	VndPerUnit *float64
	// RateEffectiveAt là thời điểm tỷ giá có hiệu lực; nil với VND hoặc khi chưa có tỷ giá.
	RateEffectiveAt *time.Time
}

// LocaleReader đọc locale và tiền tệ cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type LocaleReader interface {
	// ListEnabledLocales trả locale đang bật, sắp theo thứ tự hiển thị rồi theo mã.
	ListEnabledLocales(ctx context.Context) ([]LocaleDTO, error)
	// ListAllLocales trả mọi locale (kể cả đang tắt), sắp theo thứ tự hiển thị rồi theo mã.
	ListAllLocales(ctx context.Context) ([]LocaleAdminDTO, error)
	// ListEnabledCurrencies trả tiền tệ đang bật kèm tỷ giá có effective_at mới nhất không ở tương lai, sắp theo thứ tự rồi mã.
	ListEnabledCurrencies(ctx context.Context) ([]CurrencyDTO, error)
}

// Locales đọc danh sách locale và tiền tệ.
type Locales struct {
	reader LocaleReader
}

// NewLocales ghép handler từ port đọc (gọi ở cmd/localization).
func NewLocales(reader LocaleReader) *Locales {
	return &Locales{reader: reader}
}

// ListEnabled trả locale đang bật; công khai (shop, admin, BFF đều cần).
func (handler *Locales) ListEnabled(ctx context.Context) ([]LocaleDTO, error) {
	return handler.reader.ListEnabledLocales(ctx)
}

// ListAll trả mọi locale cho màn quản trị ngôn ngữ. Lỗi: authz.ErrForbidden nếu thiếu app.PermissionLocaleManage.
func (handler *Locales) ListAll(ctx context.Context) ([]LocaleAdminDTO, error) {
	if err := authz.Ensure(ctx, app.PermissionLocaleManage, ""); err != nil {
		return nil, err
	}
	return handler.reader.ListAllLocales(ctx)
}

// ListCurrencies trả tiền tệ hiển thị đang bật kèm tỷ giá hiện hành; công khai.
func (handler *Locales) ListCurrencies(ctx context.Context) ([]CurrencyDTO, error) {
	return handler.reader.ListEnabledCurrencies(ctx)
}
