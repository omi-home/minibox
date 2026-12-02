// Package domain chứa aggregate của service catalog (BRD BR-CAT-01/02, spec §6.6): Category (cây danh mục), Taxon (bộ sưu
// tập/thẻ), ProductType (nhóm sản phẩm và bộ thuộc tính). Bất biến và chuyển trạng thái, không I/O; aggregate gom Event để
// app ghi audit trong cùng transaction. Chỉ import stdlib và pkg thuần.
package domain

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// DefaultLocale là locale mặc định và fallback cuối của mọi chuỗi fallback; mọi bản dịch của catalog bắt buộc có nó.
const DefaultLocale = "vi"

// Giới hạn độ dài của bản dịch danh mục/bộ sưu tập/thẻ (khớp CHECK ở services/catalog/database/tables/*_translation.sql).
const (
	NameMaxLength        = 200
	DescriptionMaxLength = 5000
	SlugMaxLength        = 200
)

// Dạng locale/slug/mã dùng chung cho catalog, khớp CHECK ở services/catalog/database. RE2 không có chế độ nhiều dòng nên
// '$' không nhận '\n' cuối chuỗi.
var (
	localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	// slugPattern: chữ thường/chữ không phân hoa thường (CJK…)/số, nối bằng một dấu '-'.
	slugPattern = regexp.MustCompile(`^[\p{Ll}\p{Lo}\p{Lm}\p{Mn}\p{Nd}]+(-[\p{Ll}\p{Lo}\p{Lm}\p{Mn}\p{Nd}]+)*$`)
	// codePattern: mã ổn định (nhóm, thuộc tính, giá trị): ASCII chữ thường/số, bắt đầu bằng chữ, nối bằng '-'.
	codePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
)

// IsValidLocale báo code có đúng dạng BCP 47 được hỗ trợ (vi, en, zh-Hant) không.
func IsValidLocale(code string) bool { return localePattern.MatchString(code) }

// Translation là nội dung dịch của danh mục hoặc bộ sưu tập/thẻ ở một locale. Description rỗng = không có.
type Translation struct {
	Locale      string `json:"locale"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Slug        string `json:"slug"`
}

// SlugRedirect là slug đã bị thay của một locale: URL cũ redirect 301 về slug hiện hành (spec §6.6).
type SlugRedirect struct {
	Locale     string
	Slug       string
	ReplacedAt time.Time
}

// translationErrors là lỗi của từng aggregate khi kiểm bộ bản dịch.
type translationErrors struct {
	invalid, defaultMissing error
}

// pages là bộ bản dịch có slug theo locale và lịch sử slug, dùng chung cho Category và Taxon.
type pages struct {
	translations []Translation
	slugHistory  []SlugRedirect
}

// cleanTranslations chuẩn hoá bộ bản dịch: locale BCP 47 không lặp, tên trim 1..NameMaxLength, mô tả trim (rỗng = không có)
// tối đa DescriptionMaxLength, slug đúng dạng tối đa SlugMaxLength; bắt buộc có DefaultLocale.
func cleanTranslations(texts []Translation, errs translationErrors) ([]Translation, error) {
	if len(texts) == 0 {
		return nil, errs.defaultMissing
	}
	clean := make([]Translation, 0, len(texts))
	for _, text := range texts {
		name, description := strings.TrimSpace(text.Name), strings.TrimSpace(text.Description)
		duplicate := slices.ContainsFunc(clean, func(other Translation) bool { return other.Locale == text.Locale })
		if !IsValidLocale(text.Locale) || !slugPattern.MatchString(text.Slug) || utf8.RuneCountInString(text.Slug) > SlugMaxLength ||
			name == "" || utf8.RuneCountInString(name) > NameMaxLength || utf8.RuneCountInString(text.Description) > DescriptionMaxLength || duplicate {
			return nil, errs.invalid
		}
		clean = append(clean, Translation{Locale: text.Locale, Name: name, Description: description, Slug: text.Slug})
	}
	if !slices.ContainsFunc(clean, func(text Translation) bool { return text.Locale == DefaultLocale }) {
		return nil, errs.defaultMissing
	}
	return clean, nil
}

// replace thay hết bộ bản dịch bằng clean (đã chuẩn hoá). Slug đổi hoặc locale bị bỏ thì slug cũ vào lịch sử; slug hiện hành
// lấy lại từ lịch sử thì không còn là redirect.
func (current *pages) replace(clean []Translation, now time.Time) {
	for _, old := range current.translations {
		index := slices.IndexFunc(clean, func(text Translation) bool { return text.Locale == old.Locale })
		if index < 0 || clean[index].Slug != old.Slug {
			current.retire(old.Locale, old.Slug, now)
		}
	}
	current.translations = slices.Clone(clean)
	current.slugHistory = slices.DeleteFunc(current.slugHistory, func(redirect SlugRedirect) bool {
		return slices.ContainsFunc(clean, func(text Translation) bool { return text.Locale == redirect.Locale && text.Slug == redirect.Slug })
	})
}

func (current *pages) retire(locale, slug string, now time.Time) {
	if !slices.ContainsFunc(current.slugHistory, func(redirect SlugRedirect) bool { return redirect.Locale == locale && redirect.Slug == slug }) {
		current.slugHistory = append(current.slugHistory, SlugRedirect{Locale: locale, Slug: slug, ReplacedAt: now})
	}
}

// LocalizedText là đoạn văn bản ở một locale (cảnh báo, hướng dẫn).
type LocalizedText struct {
	Locale string `json:"locale"`
	Text   string `json:"text"`
}

// cleanLocalizedTexts chuẩn hoá danh sách: locale BCP 47 không lặp, nội dung trim 1..maxLength ký tự, có DefaultLocale nếu
// không rỗng. ok = false nếu sai.
func cleanLocalizedTexts(items []LocalizedText, maxLength int) (clean []LocalizedText, ok bool) {
	clean = make([]LocalizedText, 0, len(items))
	for _, item := range items {
		text := strings.TrimSpace(item.Text)
		if !IsValidLocale(item.Locale) || text == "" || utf8.RuneCountInString(text) > maxLength ||
			slices.ContainsFunc(clean, func(other LocalizedText) bool { return other.Locale == item.Locale }) {
			return nil, false
		}
		clean = append(clean, LocalizedText{Locale: item.Locale, Text: text})
	}
	if len(clean) > 0 && !slices.ContainsFunc(clean, func(item LocalizedText) bool { return item.Locale == DefaultLocale }) {
		return nil, false
	}
	return clean, true
}

// LocaleReplica là bản sao một locale của localization (bảng locale_replica): đang bật và fallback (rỗng = DefaultLocale).
type LocaleReplica struct {
	Enabled  bool
	Fallback string
}

// localeNameMaxLength là độ dài tối đa của tên tự gọi của locale (CHECK của bảng locale_replica).
const localeNameMaxLength = 100

// LocaleReplicaRecord là trạng thái đầy đủ của một locale nhận từ localization.LocaleChanged.v1 để ghi đè bản sao.
// Fallback rỗng = rơi về DefaultLocale.
type LocaleReplicaRecord struct {
	Code      string
	Name      string
	Enabled   bool
	SortOrder int32
	Fallback  string
}

// NewLocaleReplicaRecord kiểm mã và fallback dạng BCP 47 (fallback khác mã), tên 1..100 ký tự sau trim.
// Lỗi: ErrValidationFailed.
func NewLocaleReplicaRecord(code, name string, enabled bool, sortOrder int32, fallback string) (LocaleReplicaRecord, error) {
	name = strings.TrimSpace(name)
	if !IsValidLocale(code) || name == "" || utf8.RuneCountInString(name) > localeNameMaxLength ||
		(fallback != "" && (!IsValidLocale(fallback) || fallback == code)) {
		return LocaleReplicaRecord{}, ErrValidationFailed
	}
	return LocaleReplicaRecord{Code: code, Name: name, Enabled: enabled, SortOrder: sortOrder, Fallback: fallback}, nil
}

// LocaleChain dựng chuỗi fallback của locale theo bản sao locale (spec §6.6): locale → fallback → … → DefaultLocale.
// Locale không có hoặc đang tắt thì chỉ [DefaultLocale]; dữ liệu có vòng thì [locale, DefaultLocale].
func LocaleChain(locale string, replicas map[string]LocaleReplica) []string {
	if replica, ok := replicas[locale]; !ok || !replica.Enabled {
		return []string{DefaultLocale}
	}
	var chain []string
	for current := locale; current != ""; current = replicas[current].Fallback {
		if slices.Contains(chain, current) {
			return []string{locale, DefaultLocale}
		}
		chain = append(chain, current)
	}
	if !slices.Contains(chain, DefaultLocale) {
		chain = append(chain, DefaultLocale)
	}
	return chain
}

// PickPerKey chọn cho mỗi khoá một dòng có locale đứng trước nhất trong chain; dòng có locale ngoài chain bị bỏ, khoá không
// có dòng nào thuộc chain thì vắng trong kết quả.
func PickPerKey[Row any](rows []Row, key func(Row) string, locale func(Row) string, chain []string) map[string]Row {
	best := make(map[string]Row, len(rows))
	rank := make(map[string]int, len(rows))
	for _, row := range rows {
		position := slices.Index(chain, locale(row))
		if position < 0 {
			continue
		}
		if current, ok := rank[key(row)]; !ok || position < current {
			best[key(row)], rank[key(row)] = row, position
		}
	}
	return best
}

// Event là thay đổi nghiệp vụ aggregate vừa ghi nhận; tầng app ghi mỗi event một dòng audit_log trong cùng transaction.
// Payload là struct có thẻ json, chỉ chứa trường cần cho truy vết.
type Event struct {
	Action        string
	AggregateType string
	AggregateID   string
	Payload       any
}

// events gom Event của một aggregate.
type events struct {
	pending []Event
}

func (recorder *events) record(action, aggregateType, aggregateID string, payload any) {
	recorder.pending = append(recorder.pending, Event{Action: action, AggregateType: aggregateType, AggregateID: aggregateID, Payload: payload})
}

// PullEvents trả các event đã ghi nhận và xoá danh sách (app ghi audit một lần).
func (recorder *events) PullEvents() []Event {
	pending := recorder.pending
	recorder.pending = nil
	return pending
}
