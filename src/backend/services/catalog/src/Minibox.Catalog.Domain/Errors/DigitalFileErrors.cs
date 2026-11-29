using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.Files;

namespace Minibox.Catalog.Domain.Errors;

/// <summary>Lỗi nghiệp vụ của <see cref="DigitalFile"/>; mã ổn định cho client và ProblemDetails.</summary>
public static class DigitalFileErrors
{
    /// <summary>Không có file số theo Id.</summary>
    public static readonly Error NotFound = Error.NotFound("DigitalFile.NotFound", "Không tìm thấy file số.");

    /// <summary>Tên rỗng hoặc quá dài.</summary>
    public static readonly Error NameInvalid = Error.Validation("DigitalFile.NameInvalid", $"Tên file số 1..{DigitalFile.NameMaxLength} ký tự.");

    /// <summary>Upload không có, không phải file in hoặc chưa đạt kiểm.</summary>
    public static readonly Error UploadNotReady = Error.Validation("DigitalFile.UploadNotReady",
        "Phiên bản file phải là file in đã tải lên và đạt kiểm (status 'ready').");

    /// <summary>Upload đã là nội dung của một phiên bản khác.</summary>
    public static readonly Error UploadAlreadyUsed = Error.Conflict("DigitalFile.UploadAlreadyUsed", "Upload này đã được dùng cho một phiên bản file.");

    /// <summary>Biến thể không thuộc sản phẩm.</summary>
    public static readonly Error VariantNotInProduct = Error.Validation("DigitalFile.VariantNotInProduct", "Biến thể không thuộc sản phẩm.");
}
