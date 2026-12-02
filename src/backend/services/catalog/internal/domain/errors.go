package domain

import (
	"fmt"
	"strings"

	"minibox/pkg/apperr"
)

// Mã lỗi ổn định của service catalog (mã không đổi giữa các phiên bản); BFF ánh xạ Code sang thông báo theo locale.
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

// ErrSameActor: người gửi duyệt tự duyệt/từ chối (tách người tạo và người duyệt).
var ErrSameActor = apperr.New(apperr.Forbidden, "SeparationOfDuties.SameActor", "Người tạo/gửi không được tự duyệt.")

// Lỗi của Product, biến thể và bản sửa.
var (
	// ErrProductNotFound: không có sản phẩm theo id.
	ErrProductNotFound = apperr.New(apperr.NotFound, "Product.NotFound", "Không tìm thấy sản phẩm.")
	// ErrProductTranslationInvalid: bản dịch sai (locale, tên, mô tả, SEO, slug, locale lặp).
	ErrProductTranslationInvalid = apperr.New(apperr.Validation, "Product.TranslationInvalid",
		fmt.Sprintf("Bản dịch không hợp lệ: locale BCP 47 không lặp, tên 1..%d ký tự, mô tả tối đa %d, SEO title tối đa %d, SEO description tối đa %d, "+
			"slug chữ thường/số nối bằng '-' tối đa %d ký tự.", NameMaxLength, ProductDescriptionMaxLength, SeoTitleMaxLength, SeoDescriptionMaxLength, SlugMaxLength))
	// ErrProductDefaultTranslationMissing: thiếu bản dịch DefaultLocale.
	ErrProductDefaultTranslationMissing = apperr.New(apperr.Validation, "Product.DefaultTranslationMissing",
		fmt.Sprintf("Sản phẩm phải có bản dịch '%s'.", DefaultLocale))
	// ErrProductSlugTaken: slug đã được sản phẩm khác dùng ở cùng locale.
	ErrProductSlugTaken = apperr.New(apperr.Conflict, "Product.SlugTaken", "Slug đã được dùng ở cùng ngôn ngữ.")
	// ErrProductAttributeValueInvalid: giá trị thuộc tính mô tả sai (ngoài nhóm, lặp, là thuộc tính tạo biến thể, sai kiểu).
	ErrProductAttributeValueInvalid = apperr.New(apperr.Validation, "Product.AttributeValueInvalid",
		fmt.Sprintf("Giá trị thuộc tính không hợp lệ: thuộc tính phải thuộc nhóm của sản phẩm, không lặp, không phải thuộc tính tạo biến thể; "+
			"text 1..%d ký tự, number là số, boolean 'true'/'false', select đúng một mã cho phép, multi_select ít nhất một mã cho phép.", TextValueMaxLength))
	// ErrProductTypeLocked: đổi nhóm của sản phẩm đã có biến thể.
	ErrProductTypeLocked = apperr.New(apperr.Conflict, "Product.ProductTypeLocked", "Sản phẩm đã có biến thể nên không đổi nhóm được.")
	// ErrSKUInvalid: SKU sai dạng.
	ErrSKUInvalid = apperr.New(apperr.Validation, "Product.SkuInvalid",
		"SKU không hợp lệ: 1..64 ký tự chữ/số ASCII, '.', '_', '-', bắt đầu bằng chữ hoặc số (không phân biệt hoa thường).")
	// ErrSKUTaken: SKU đã được biến thể khác dùng (toàn hệ thống).
	ErrSKUTaken = apperr.New(apperr.Conflict, "Product.SkuTaken", "SKU đã được dùng.")
	// ErrVariantOptionsInvalid: tổ hợp không đúng một giá trị cho phép cho mỗi thuộc tính tạo biến thể.
	ErrVariantOptionsInvalid = apperr.New(apperr.Validation, "Product.VariantOptionsInvalid",
		"Tổ hợp không hợp lệ: chọn đúng một giá trị cho phép cho mỗi thuộc tính tạo biến thể của nhóm, không thêm thuộc tính khác.")
	// ErrVariantCombinationTaken: tổ hợp đã có biến thể.
	ErrVariantCombinationTaken = apperr.New(apperr.Conflict, "Product.VariantCombinationTaken", "Tổ hợp này đã có biến thể.")
	// ErrVariantDataInvalid: dữ liệu riêng của biến thể sai.
	ErrVariantDataInvalid = apperr.New(apperr.Validation, "Product.VariantDataInvalid",
		fmt.Sprintf("Dữ liệu biến thể không hợp lệ: chế độ theo dõi sku/lot/serial, phương thức cung cấp stock_only/made_to_order/stock_then_make, "+
			"khối lượng/kích thước > 0, tối đa %d ảnh, khoá ảnh 1..%d ký tự.", MaxVariantImages, ImageKeyMaxLength))
	// ErrVariantNotFound: sản phẩm không có biến thể theo id (hoặc biến thể không công khai).
	ErrVariantNotFound = apperr.New(apperr.NotFound, "Product.VariantNotFound", "Không tìm thấy biến thể.")
	// ErrProductTransitionInvalid: hành động không hợp lệ ở trạng thái hiện tại.
	ErrProductTransitionInvalid = apperr.New(apperr.Conflict, "Product.TransitionInvalid", "Không thể chuyển trạng thái này từ trạng thái hiện tại.")
	// ErrReasonRequired: từ chối/tạm dừng thiếu lý do hoặc lý do quá dài.
	ErrReasonRequired = apperr.New(apperr.Validation, "Product.ReasonRequired",
		fmt.Sprintf("Từ chối và tạm dừng bắt buộc có lý do (tối đa %d ký tự).", ReasonMaxLength))
	// ErrCostInvalid: cấu phần chi phí ngoài 0..MaxPrice.
	ErrCostInvalid = apperr.New(apperr.Validation, "Product.CostInvalid", fmt.Sprintf("Mỗi cấu phần chi phí phải là số nguyên VND từ 0 đến %d.", MaxPrice))
	// ErrCostNotEstimated: biến thể chưa có ước tính chi phí.
	ErrCostNotEstimated = apperr.New(apperr.NotFound, "Product.CostNotEstimated", "Biến thể chưa có ước tính chi phí.")
	// ErrPriceInvalid: giá bán ngoài 1..MaxPrice.
	ErrPriceInvalid = apperr.New(apperr.Validation, "Product.PriceInvalid", fmt.Sprintf("Giá bán phải là số nguyên VND từ 1 đến %d.", MaxPrice))
	// ErrUsageInvalid: thông tin sử dụng sai.
	ErrUsageInvalid = apperr.New(apperr.Validation, "Product.UsageInvalid",
		fmt.Sprintf("Thông tin sử dụng: locale BCP 47 không lặp, có '%s', mỗi bản 1..%d ký tự.", DefaultLocale, UsageMaxLength))
	// ErrClaimInvalid: tuyên bố an toàn sai (loại, số lượng, nội dung).
	ErrClaimInvalid = apperr.New(apperr.Validation, "Product.ClaimInvalid",
		fmt.Sprintf("Tuyên bố an toàn: loại thuộc %s, tối đa %d, nội dung có '%s', mỗi bản 1..%d ký tự.", strings.Join(ClaimKinds, "/"), MaxClaims,
			DefaultLocale, ClaimMaxLength))
	// ErrClaimEvidenceMissing: tuyên bố thiếu tệp căn cứ đã tải lên và đạt kiểm.
	ErrClaimEvidenceMissing = apperr.New(apperr.Validation, "Product.ClaimEvidenceMissing",
		"Tuyên bố an toàn thủy sinh/vật liệu phải gắn tệp căn cứ đã tải lên và đạt kiểm.")
	// ErrSafetyInfoMissing: nhóm bắt buộc thông tin an toàn mà sản phẩm chưa có (khi áp bản sửa).
	ErrSafetyInfoMissing = apperr.New(apperr.Conflict, "Product.SafetyInfoMissing",
		"Nhóm sản phẩm bắt buộc thông tin sử dụng và an toàn; bổ sung trước khi gửi duyệt.")
	// ErrRevisionLocked: bản sửa đang chờ duyệt.
	ErrRevisionLocked = apperr.New(apperr.Conflict, "Product.RevisionLocked", "Bản sửa đang chờ duyệt, chưa sửa thêm được.")
	// ErrRevisionTransitionInvalid: chuyển trạng thái bản sửa không hợp lệ.
	ErrRevisionTransitionInvalid = apperr.New(apperr.Conflict, "Product.RevisionTransitionInvalid", "Không thể chuyển trạng thái bản sửa này.")
	// ErrRevisionNotFound: sản phẩm không có bản sửa đang mở.
	ErrRevisionNotFound = apperr.New(apperr.NotFound, "Product.RevisionNotFound", "Sản phẩm không có bản sửa đang mở.")
)

// Lỗi của FileUpload.
var (
	// ErrUploadNotFound: không có upload theo id.
	ErrUploadNotFound = apperr.New(apperr.NotFound, "Upload.NotFound", "Không tìm thấy upload.")
	// ErrUploadFileNameInvalid: tên file rỗng, quá dài hoặc chứa ký tự điều khiển/dấu phân cách đường dẫn.
	ErrUploadFileNameInvalid = apperr.New(apperr.Validation, "Upload.FileNameInvalid",
		fmt.Sprintf("Tên file 1..%d ký tự, không chứa ký tự điều khiển, '/' hay '\\'.", UploadFileNameMaxLength))
	// ErrUploadPurposeInvalid: mục đích upload lạ.
	ErrUploadPurposeInvalid = apperr.New(apperr.Validation, "Upload.PurposeInvalid",
		fmt.Sprintf("Mục đích upload thuộc %s/%s.", UploadPurposePrintFile, UploadPurposeEvidence))
	// ErrUploadTypeNotAllowed: Content-Type không thuộc loại nhận của mục đích.
	ErrUploadTypeNotAllowed = apperr.New(apperr.Validation, "Upload.TypeNotAllowed",
		"Loại file không được nhận: file in STL/3MF/STEP, tệp căn cứ PNG/JPEG/PDF.")
	// ErrUploadSizeInvalid: dung lượng khai ngoài giới hạn.
	ErrUploadSizeInvalid = apperr.New(apperr.Validation, "Upload.SizeInvalid", fmt.Sprintf("Dung lượng file 1..%d byte.", UploadMaxBytes))
	// ErrUploadAlreadyInspected: upload đã có kết quả kiểm, không báo xong lại được.
	ErrUploadAlreadyInspected = apperr.New(apperr.Conflict, "Upload.AlreadyInspected", "Upload đã được kiểm xong.")
)

// Lỗi của DigitalFile.
var (
	// ErrDigitalFileNotFound: không có file số theo id.
	ErrDigitalFileNotFound = apperr.New(apperr.NotFound, "DigitalFile.NotFound", "Không tìm thấy file số.")
	// ErrDigitalFileNameInvalid: tên rỗng hoặc quá dài.
	ErrDigitalFileNameInvalid = apperr.New(apperr.Validation, "DigitalFile.NameInvalid",
		fmt.Sprintf("Tên file số 1..%d ký tự.", DigitalFileNameMaxLength))
	// ErrDigitalFileUploadNotReady: upload không có, không phải file in hoặc chưa đạt kiểm.
	ErrDigitalFileUploadNotReady = apperr.New(apperr.Validation, "DigitalFile.UploadNotReady",
		"Phiên bản file phải là file in đã tải lên và đạt kiểm (status 'ready').")
	// ErrDigitalFileUploadAlreadyUsed: upload đã là nội dung của một phiên bản file.
	ErrDigitalFileUploadAlreadyUsed = apperr.New(apperr.Conflict, "DigitalFile.UploadAlreadyUsed", "Upload này đã được dùng cho một phiên bản file.")
	// ErrDigitalFileVariantNotInProduct: biến thể không thuộc sản phẩm.
	ErrDigitalFileVariantNotInProduct = apperr.New(apperr.Validation, "DigitalFile.VariantNotInProduct", "Biến thể không thuộc sản phẩm.")
	// ErrFileSourceInvalid: hồ sơ nguồn/giấy phép bán sai (loại, thiếu chủ sở hữu/giấy phép với nguồn bên thứ ba, URL, độ dài).
	ErrFileSourceInvalid = apperr.New(apperr.Validation, "DigitalFile.SourceInvalid",
		fmt.Sprintf("Hồ sơ nguồn không hợp lệ: nguồn bên thứ ba cần chủ sở hữu và giấy phép, URL http(s), mỗi trường tối đa %d ký tự.", FileSourceTextMaxLength))
	// ErrFileEvidenceInvalid: tệp bằng chứng không có, không phải tệp căn cứ đã đạt kiểm hoặc không thuộc người gọi/file.
	ErrFileEvidenceInvalid = apperr.New(apperr.Validation, "DigitalFile.EvidenceInvalid",
		"Bằng chứng giấy phép phải là tệp căn cứ đã tải lên và đạt kiểm (status 'ready').")
	// ErrLicenseBroaderThanSource: giấy phép bán cho người mua nhiều quyền hơn nguồn cấp.
	ErrLicenseBroaderThanSource = apperr.New(apperr.Validation, "DigitalFile.LicenseBroaderThanSource",
		"Giấy phép bán kèm file rộng hơn quyền của nguồn (phân phối file, cấp quyền in-bán hoặc chia sẻ lại).")
	// ErrLicenseNarrowerThanSource: giấy phép bán bỏ điều khoản nguồn bắt buộc giữ (ghi công, chia sẻ tương tự).
	ErrLicenseNarrowerThanSource = apperr.New(apperr.Validation, "DigitalFile.LicenseNarrowerThanSource",
		"Giấy phép bán kèm file hẹp hơn trái phép so với giấy phép nguồn (thiếu ghi công hoặc cấm chia sẻ khi nguồn buộc chia sẻ tương tự).")
)

// Lỗi của ProductGallery.
var (
	// ErrProductMediaInvalid: thiếu id media, alt sai (locale, độ dài, thiếu DefaultLocale) hoặc quá nhiều mục.
	ErrProductMediaInvalid = apperr.New(apperr.Validation, "ProductMedia.MediaInvalid",
		fmt.Sprintf("Media không hợp lệ: cần id ảnh, tối đa %d mục, alt theo locale có '%s' và tối đa %d ký tự.", GalleryMaxItems, DefaultLocale, MediaAltMaxLength))
	// ErrProductPreviewInvalid: mã băm asset xem trước không phải SHA-256 hex thường.
	ErrProductPreviewInvalid = apperr.New(apperr.Validation, "ProductMedia.PreviewInvalid",
		fmt.Sprintf("Asset xem trước cần SHA-256 hex thường 64 ký tự, tối đa %d mục; không nhận key hay đường dẫn.", GalleryMaxItems))
	// ErrProductMediaVariantNotInProduct: biến thể không thuộc sản phẩm.
	ErrProductMediaVariantNotInProduct = apperr.New(apperr.Validation, "ProductMedia.VariantNotInProduct", "Biến thể không thuộc sản phẩm.")
)

// SubmissionIncomplete trả lỗi Product.SubmissionIncomplete (409) kèm danh sách mã còn thiếu gaps ở Details.
func SubmissionIncomplete(gaps []string) error {
	err := apperr.New(apperr.Conflict, "Product.SubmissionIncomplete", "Sản phẩm chưa đủ điều kiện: "+strings.Join(gaps, ", ")+".")
	err.Details = gaps
	return err
}

// translationRules là mô tả chung của lỗi bản dịch danh mục/bộ sưu tập/thẻ.
var translationRules = fmt.Sprintf("Bản dịch không hợp lệ: locale BCP 47 không lặp, tên 1..%d ký tự, mô tả tối đa %d, "+
	"slug chữ thường/số nối bằng '-' tối đa %d ký tự.", NameMaxLength, DescriptionMaxLength, SlugMaxLength)
