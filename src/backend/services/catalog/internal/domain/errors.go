package domain

import (
	"fmt"
	"strings"

	"minibox/pkg/apperr"
)

// Mã lỗi ổn định của service catalog (giữ nguyên mã của bản .NET); BFF ánh xạ Code sang thông báo theo locale.
var (
	// ErrVersionConflict: bản ghi đã bị lệnh khác sửa sau phiên bản client đang có.
	ErrVersionConflict = apperr.New(apperr.Conflict, "Concurrency.VersionConflict", "Dữ liệu đã thay đổi, hãy tải lại.")
	// ErrValidationFailed: dữ liệu vào sai hình thức (locale của request, số bản dịch/thuộc tính vượt giới hạn).
	ErrValidationFailed = apperr.New(apperr.Validation, "Validation.Failed", "Dữ liệu không hợp lệ.")
)

// Lỗi của Category.
var (
	// ErrCategoryNotFound: không có danh mục (hoặc cha) theo id, hoặc cha đã bị xóa.
	ErrCategoryNotFound = apperr.New(apperr.NotFound, "Category.NotFound", "Không tìm thấy danh mục.")
	// ErrCategoryTranslationInvalid: bản dịch sai (locale BCP 47, tên, mô tả, slug, locale lặp).
	ErrCategoryTranslationInvalid = apperr.New(apperr.Validation, "Category.TranslationInvalid", translationRules)
	// ErrCategoryDefaultTranslationMissing: thiếu bản dịch DefaultLocale.
	ErrCategoryDefaultTranslationMissing = apperr.New(apperr.Validation, "Category.DefaultTranslationMissing",
		fmt.Sprintf("Danh mục phải có bản dịch '%s'.", DefaultLocale))
	// ErrCategorySlugTaken: slug đã được danh mục khác dùng ở cùng locale.
	ErrCategorySlugTaken = apperr.New(apperr.Conflict, "Category.SlugTaken", "Slug đã được dùng ở cùng ngôn ngữ.")
	// ErrCategoryCycle: cha mới là chính danh mục hoặc con/cháu của nó.
	ErrCategoryCycle = apperr.New(apperr.Validation, "Category.Cycle", "Không thể đặt danh mục vào chính nó hoặc danh mục con của nó.")
	// ErrCategoryHasActiveChildren: còn danh mục con chưa xóa.
	ErrCategoryHasActiveChildren = apperr.New(apperr.Failure, "Category.HasActiveChildren",
		"Danh mục còn danh mục con; chuyển hoặc xóa các danh mục con trước.")
	// ErrCategoryArchived: danh mục đã xóa mềm, không sửa/di chuyển được.
	ErrCategoryArchived = apperr.New(apperr.Failure, "Category.Archived", "Danh mục đã bị xóa.")
)

// Lỗi của Taxon (bộ sưu tập/thẻ).
var (
	// ErrTaxonNotFound: không có bộ sưu tập/thẻ theo id ở loại yêu cầu.
	ErrTaxonNotFound = apperr.New(apperr.NotFound, "Taxon.NotFound", "Không tìm thấy bộ sưu tập/thẻ.")
	// ErrTaxonKindInvalid: loại không phải collection/tag.
	ErrTaxonKindInvalid = apperr.New(apperr.Validation, "Taxon.KindInvalid", "Loại phải là 'collection' hoặc 'tag'.")
	// ErrTaxonTranslationInvalid: bản dịch sai (locale BCP 47, tên, mô tả, slug, locale lặp).
	ErrTaxonTranslationInvalid = apperr.New(apperr.Validation, "Taxon.TranslationInvalid", translationRules)
	// ErrTaxonDefaultTranslationMissing: thiếu bản dịch DefaultLocale.
	ErrTaxonDefaultTranslationMissing = apperr.New(apperr.Validation, "Taxon.DefaultTranslationMissing",
		fmt.Sprintf("Bộ sưu tập/thẻ phải có bản dịch '%s'.", DefaultLocale))
	// ErrTaxonSlugTaken: slug đã được bộ sưu tập/thẻ khác dùng ở cùng locale (slug chung cho cả hai loại).
	ErrTaxonSlugTaken = apperr.New(apperr.Conflict, "Taxon.SlugTaken", "Slug đã được dùng ở cùng ngôn ngữ.")
	// ErrTaxonArchived: đã xóa mềm, không sửa được.
	ErrTaxonArchived = apperr.New(apperr.Failure, "Taxon.Archived", "Bộ sưu tập/thẻ đã bị xóa.")
)

// Lỗi của ProductType (nhóm sản phẩm và bộ thuộc tính).
var (
	// ErrProductTypeNotFound: không có nhóm sản phẩm theo id.
	ErrProductTypeNotFound = apperr.New(apperr.NotFound, "ProductType.NotFound", "Không tìm thấy nhóm sản phẩm.")
	// ErrProductTypeCodeInvalid: mã nhóm sai dạng.
	ErrProductTypeCodeInvalid = apperr.New(apperr.Validation, "ProductType.CodeInvalid",
		fmt.Sprintf("Mã nhóm gồm chữ thường/số ASCII nối bằng '-', bắt đầu bằng chữ, tối đa %d ký tự.", CodeMaxLength))
	// ErrProductTypeCodeTaken: mã nhóm đã được nhóm khác dùng (kể cả nhóm đã xóa).
	ErrProductTypeCodeTaken = apperr.New(apperr.Conflict, "ProductType.CodeTaken", "Mã nhóm sản phẩm đã được dùng.")
	// ErrProductTypeTranslationInvalid: tên nhóm sai (locale BCP 47, tên rỗng/quá dài, locale lặp).
	ErrProductTypeTranslationInvalid = apperr.New(apperr.Validation, "ProductType.TranslationInvalid",
		fmt.Sprintf("Bản dịch không hợp lệ: locale BCP 47 không lặp, tên 1..%d ký tự.", LabelMaxLength))
	// ErrProductTypeDefaultTranslationMissing: thiếu nhãn DefaultLocale ở tên nhóm, thuộc tính hoặc giá trị.
	ErrProductTypeDefaultTranslationMissing = apperr.New(apperr.Validation, "ProductType.DefaultTranslationMissing",
		fmt.Sprintf("Nhóm, thuộc tính và giá trị cho phép phải có nhãn '%s'.", DefaultLocale))
	// ErrProductTypeAttributeInvalid: thuộc tính sai (mã, kiểu, đơn vị, giá trị cho phép, nhãn).
	ErrProductTypeAttributeInvalid = apperr.New(apperr.Validation, "ProductType.AttributeInvalid",
		fmt.Sprintf("Thuộc tính không hợp lệ: mã không trùng trong nhóm, kiểu thuộc %s, đơn vị chỉ cho number (tối đa %d ký tự), "+
			"select/multi_select cần giá trị cho phép (mã không trùng), kiểu khác không có; nhãn 1..%d ký tự, locale không lặp.",
			strings.Join(AttributeTypes, "/"), UnitMaxLength, LabelMaxLength))
	// ErrProductTypeVariantRequiresSelect: thuộc tính tạo biến thể không phải kiểu select.
	ErrProductTypeVariantRequiresSelect = apperr.New(apperr.Validation, "ProductType.VariantRequiresSelect",
		"Thuộc tính tạo biến thể phải có kiểu 'select' (giá trị rời rạc).")
	// ErrProductTypeAttributeInUse: bỏ, đổi kiểu, đổi cờ tạo biến thể của thuộc tính đang có giá trị ở sản phẩm, hoặc bỏ giá
	// trị cho phép đang được dùng.
	ErrProductTypeAttributeInUse = apperr.New(apperr.Conflict, "ProductType.AttributeInUse",
		"Thuộc tính hoặc giá trị cho phép đang được sản phẩm dùng: không bỏ, đổi kiểu hay chuyển sang tạo biến thể được.")
	// ErrProductTypeArchived: đã xóa mềm, không sửa được.
	ErrProductTypeArchived = apperr.New(apperr.Failure, "ProductType.Archived", "Nhóm sản phẩm đã bị xóa.")
	// ErrProductTypeWarningInvalid: cảnh báo an toàn sai (locale, nội dung, thiếu DefaultLocale).
	ErrProductTypeWarningInvalid = apperr.New(apperr.Validation, "ProductType.WarningInvalid",
		fmt.Sprintf("Cảnh báo: locale BCP 47 không lặp, có '%s', mỗi bản 1..%d ký tự.", DefaultLocale, WarningMaxLength))
)

// translationRules là mô tả chung của lỗi bản dịch danh mục/bộ sưu tập/thẻ.
var translationRules = fmt.Sprintf("Bản dịch không hợp lệ: locale BCP 47 không lặp, tên 1..%d ký tự, mô tả tối đa %d, "+
	"slug chữ thường/số nối bằng '-' tối đa %d ký tự.", NameMaxLength, DescriptionMaxLength, SlugMaxLength)
