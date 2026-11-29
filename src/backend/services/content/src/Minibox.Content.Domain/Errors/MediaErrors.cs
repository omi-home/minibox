using Minibox.BuildingBlocks.Domain;
using Minibox.Content.Domain.Aggregates.Media;

namespace Minibox.Content.Domain.Errors;

/// <summary>Lỗi nghiệp vụ của <see cref="MediaImage"/>; mã ổn định cho client và ProblemDetails.</summary>
public static class MediaErrors
{
    /// <summary>Không có ảnh theo Id.</summary>
    public static readonly Error NotFound = Error.NotFound("Media.NotFound", "Không tìm thấy ảnh.");

    /// <summary>Tên file rỗng, quá dài hoặc chứa ký tự cấm.</summary>
    public static readonly Error FileNameInvalid = Error.Validation("Media.FileNameInvalid",
        $"Tên file 1..{MediaImage.FileNameMaxLength} ký tự, không chứa ký tự điều khiển, '/' hay '\\'.");

    /// <summary>Loại ảnh không nhận.</summary>
    public static readonly Error TypeNotAllowed = Error.Validation("Media.TypeNotAllowed", "Chỉ nhận ảnh image/png, image/jpeg, image/webp.");

    /// <summary>Dung lượng ngoài giới hạn.</summary>
    public static readonly Error SizeInvalid = Error.Validation("Media.SizeInvalid", $"Dung lượng 1..{MediaImage.MaxBytes} byte.");

    /// <summary>Ảnh đã có kết quả xử lý.</summary>
    public static readonly Error AlreadyProcessed = Error.Conflict("Media.AlreadyProcessed", "Ảnh đã được xử lý; tải ảnh mới nếu cần thay.");
}
