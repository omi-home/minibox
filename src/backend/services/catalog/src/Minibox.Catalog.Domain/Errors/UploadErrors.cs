using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.Uploads;

namespace Minibox.Catalog.Domain.Errors;

/// <summary>Lỗi nghiệp vụ của <see cref="FileUpload"/>; mã ổn định cho client và ProblemDetails.</summary>
public static class UploadErrors
{
    /// <summary>Không có upload theo Id.</summary>
    public static readonly Error NotFound = Error.NotFound("Upload.NotFound", "Không tìm thấy upload.");

    /// <summary>Tên file rỗng, quá dài hoặc chứa ký tự điều khiển/dấu phân cách đường dẫn.</summary>
    public static readonly Error FileNameInvalid = Error.Validation("Upload.FileNameInvalid",
        $"Tên file 1..{FileUpload.FileNameMaxLength} ký tự, không chứa ký tự điều khiển, '/' hay '\\'.");

    /// <summary>Content-Type không thuộc loại file in nhận.</summary>
    public static readonly Error TypeNotAllowed = Error.Validation("Upload.TypeNotAllowed",
        $"Chỉ nhận file in loại {string.Join("/", FileUpload.PrintKinds)}.");

    /// <summary>Dung lượng khai ngoài giới hạn.</summary>
    public static readonly Error SizeInvalid = Error.Validation("Upload.SizeInvalid",
        $"Dung lượng file 1..{FileUpload.MaxBytes} byte.");

    /// <summary>Upload đã có kết quả kiểm, không báo xong lại được.</summary>
    public static readonly Error AlreadyInspected = Error.Conflict("Upload.AlreadyInspected", "Upload đã được kiểm xong.");
}
