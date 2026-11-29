using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Domain.Errors;

/// <summary>Lỗi nghiệp vụ của <see cref="Product"/>; mã ổn định cho client và ProblemDetails.</summary>
public static class ProductErrors
{
    /// <summary>Không có sản phẩm theo Id.</summary>
    public static readonly Error NotFound = Error.NotFound("Product.NotFound", "Không tìm thấy sản phẩm.");

    /// <summary>Bản dịch sai: locale không đúng BCP 47, tên rỗng/quá dài, mô tả/SEO quá dài, slug sai dạng, hoặc locale lặp.</summary>
    public static readonly Error TranslationInvalid = Error.Validation("Product.TranslationInvalid",
        $"Bản dịch không hợp lệ: locale BCP 47 không lặp, tên 1..{Product.NameMaxLength} ký tự, mô tả tối đa {Product.DescriptionMaxLength}, " +
        $"SEO title tối đa {Product.SeoTitleMaxLength}, SEO description tối đa {Product.SeoDescriptionMaxLength}, " +
        $"slug chữ thường/số nối bằng '-' tối đa {Product.SlugMaxLength} ký tự.");

    /// <summary>Thiếu bản dịch <c>vi</c> (fallback cuối).</summary>
    public static readonly Error DefaultTranslationMissing = Error.Validation("Product.DefaultTranslationMissing",
        $"Sản phẩm phải có bản dịch '{LocaleChain.Default}'.");

    /// <summary>Slug đã được sản phẩm khác dùng ở cùng locale.</summary>
    public static readonly Error SlugTaken = Error.Conflict("Product.SlugTaken", "Slug đã được dùng ở cùng ngôn ngữ.");

    /// <summary>Giá trị thuộc tính sai: thuộc tính không thuộc nhóm hoặc khai báo lặp, thuộc tính tạo biến thể, sai kiểu, ngoài giá trị cho phép.</summary>
    public static readonly Error AttributeValueInvalid = Error.Validation("Product.AttributeValueInvalid",
        "Giá trị thuộc tính không hợp lệ: thuộc tính phải thuộc nhóm của sản phẩm, không lặp, không phải thuộc tính tạo biến thể; " +
        $"text 1..{Product.TextValueMaxLength} ký tự, number là số, boolean 'true'/'false', select đúng một mã cho phép, multi_select ít nhất một mã cho phép.");

    /// <summary>Đổi nhóm của sản phẩm đã có biến thể.</summary>
    public static readonly Error ProductTypeLocked = Error.Conflict("Product.ProductTypeLocked", "Sản phẩm đã có biến thể nên không đổi nhóm được.");

    /// <summary>SKU sai dạng.</summary>
    public static readonly Error SkuInvalid = Error.Validation("Product.SkuInvalid",
        "SKU không hợp lệ: 1..64 ký tự chữ/số ASCII, '.', '_', '-', bắt đầu bằng chữ hoặc số (không phân biệt hoa thường).");

    /// <summary>SKU đã được biến thể khác dùng (toàn hệ thống).</summary>
    public static readonly Error SkuTaken = Error.Conflict("Product.SkuTaken", "SKU đã được dùng.");

    /// <summary>Tổ hợp sai: thiếu/thừa thuộc tính tạo biến thể, thuộc tính lặp hoặc giá trị ngoài danh sách cho phép.</summary>
    public static readonly Error VariantOptionsInvalid = Error.Validation("Product.VariantOptionsInvalid",
        "Tổ hợp không hợp lệ: chọn đúng một giá trị cho phép cho mỗi thuộc tính tạo biến thể của nhóm, không thêm thuộc tính khác.");

    /// <summary>Tổ hợp đã có biến thể trong sản phẩm.</summary>
    public static readonly Error VariantCombinationTaken = Error.Conflict("Product.VariantCombinationTaken", "Tổ hợp này đã có biến thể.");

    /// <summary>Dữ liệu riêng của biến thể sai.</summary>
    public static readonly Error VariantDataInvalid = Error.Validation("Product.VariantDataInvalid",
        $"Dữ liệu biến thể không hợp lệ: chế độ theo dõi sku/lot/serial, phương thức cung cấp stock_only/made_to_order/stock_then_make, khối lượng/kích thước > 0, tối đa {Product.MaxVariantImages} ảnh, " +
        $"khoá ảnh 1..{Product.ImageKeyMaxLength} ký tự.");

    /// <summary>Không có biến thể theo Id trong sản phẩm.</summary>
    public static readonly Error VariantNotFound = Error.NotFound("Product.VariantNotFound", "Không tìm thấy biến thể.");

    /// <summary>Hành động không hợp lệ ở trạng thái hiện tại.</summary>
    public static readonly Error TransitionInvalid = Error.Conflict("Product.TransitionInvalid", "Không thể chuyển trạng thái này từ trạng thái hiện tại.");

    /// <summary>Từ chối/tạm dừng thiếu lý do, hoặc lý do quá dài.</summary>
    public static readonly Error ReasonRequired = Error.Validation("Product.ReasonRequired", $"Từ chối và tạm dừng bắt buộc có lý do (tối đa {Product.ReasonMaxLength} ký tự).");

    /// <summary>Cấu phần chi phí âm hoặc vượt <see cref="Product.MaxPrice"/> VND.</summary>
    public static readonly Error CostInvalid = Error.Validation("Product.CostInvalid", $"Mỗi cấu phần chi phí phải là số nguyên VND từ 0 đến {Product.MaxPrice}.");

    /// <summary>Biến thể chưa có ước tính chi phí.</summary>
    public static readonly Error CostNotEstimated = Error.NotFound("Product.CostNotEstimated", "Biến thể chưa có ước tính chi phí.");

    /// <summary>Giá bán ngoài 1..<see cref="Product.MaxPrice"/> VND.</summary>
    public static readonly Error PriceInvalid = Error.Validation("Product.PriceInvalid", $"Giá bán phải là số nguyên VND từ 1 đến {Product.MaxPrice}.");

    /// <summary>Thông tin sử dụng sai: locale không đúng BCP 47/lặp, nội dung rỗng/quá dài, hoặc thiếu <c>vi</c>.</summary>
    public static readonly Error UsageInvalid = Error.Validation("Product.UsageInvalid",
        $"Thông tin sử dụng: locale BCP 47 không lặp, có '{LocaleChain.Default}', mỗi bản 1..{Product.UsageMaxLength} ký tự.");

    /// <summary>Tuyên bố an toàn sai: loại lạ, quá nhiều, nội dung sai hoặc thiếu <c>vi</c>.</summary>
    public static readonly Error ClaimInvalid = Error.Validation("Product.ClaimInvalid",
        $"Tuyên bố an toàn: loại thuộc {string.Join("/", SafetyClaimKinds.All)}, tối đa {Product.MaxClaims}, nội dung có '{LocaleChain.Default}', mỗi bản 1..{Product.ClaimMaxLength} ký tự.");

    /// <summary>Tuyên bố an toàn thiếu tệp căn cứ, hoặc tệp chưa đạt kiểm/không phải tệp căn cứ.</summary>
    public static readonly Error ClaimEvidenceMissing = Error.Validation("Product.ClaimEvidenceMissing",
        "Tuyên bố an toàn thủy sinh/vật liệu phải gắn tệp căn cứ đã tải lên và đạt kiểm.");

    /// <summary>Nhóm bắt buộc thông tin sử dụng/an toàn mà sản phẩm chưa có.</summary>
    public static readonly Error SafetyInfoMissing = Error.Conflict("Product.SafetyInfoMissing",
        "Nhóm sản phẩm bắt buộc thông tin sử dụng và an toàn; bổ sung trước khi gửi duyệt.");

    /// <summary>Sản phẩm chưa đủ điều kiện gửi duyệt/xuất bản; <see cref="Error.Details"/> liệt kê mã mục thiếu (xem <see cref="Product.SubmissionGaps"/>).</summary>
    /// <param name="gaps">Mã mục thiếu, không rỗng.</param>
    /// <returns>Lỗi xung đột <c>Product.SubmissionIncomplete</c>.</returns>
    public static Error SubmissionIncomplete(IReadOnlyList<string> gaps) =>
        Error.Conflict("Product.SubmissionIncomplete", "Sản phẩm chưa đủ điều kiện: " + string.Join(", ", gaps) + ".") with { Details = gaps };

    /// <summary>Bản sửa đang chờ duyệt (hoặc đã áp dụng) nên không sửa thêm được.</summary>
    public static readonly Error RevisionLocked = Error.Conflict("Product.RevisionLocked", "Bản sửa đang chờ duyệt, chưa sửa thêm được.");

    /// <summary>Hành động bản sửa không hợp lệ ở trạng thái hiện tại, hoặc bản sửa không có thay đổi để gửi.</summary>
    public static readonly Error RevisionTransitionInvalid = Error.Conflict("Product.RevisionTransitionInvalid", "Không thể chuyển trạng thái bản sửa này.");

    /// <summary>Sản phẩm chưa có bản sửa chưa áp dụng.</summary>
    public static readonly Error RevisionNotFound = Error.NotFound("Product.RevisionNotFound", "Sản phẩm không có bản sửa đang mở.");
}
