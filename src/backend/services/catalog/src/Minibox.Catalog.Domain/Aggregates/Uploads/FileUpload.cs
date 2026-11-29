using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Domain.Aggregates.Uploads;

/// <summary>Trạng thái upload (giá trị cột <c>file_upload.status</c>).</summary>
public static class UploadStatuses
{
    /// <summary>Đã cấp presigned PUT, chờ client tải lên và báo xong.</summary>
    public const string Pending = "pending";

    /// <summary>Client báo xong, đang kiểm định dạng + quét ClamAV.</summary>
    public const string Scanning = "scanning";

    /// <summary>Đạt, file đã ở key dùng được.</summary>
    public const string Ready = "ready";

    /// <summary>Không đạt, file đã bị xoá; không dùng được.</summary>
    public const string Rejected = "rejected";
}

/// <summary>Mục đích upload (giá trị cột <c>file_upload.purpose</c>), quyết định bucket và loại file nhận.</summary>
public static class UploadPurposes
{
    /// <summary>File in (bucket <c>catalog-files</c>): STL, 3MF, STEP.</summary>
    public const string PrintFile = "print_file";

    /// <summary>Tệp căn cứ cho tuyên bố an toàn/nguồn quyền (bucket <c>catalog-evidence</c>): PNG, JPEG, PDF.</summary>
    public const string Evidence = "evidence";

    /// <summary>Loại file nhận theo mục đích (theo <c>FileSignatures</c>).</summary>
    public static readonly IReadOnlyDictionary<string, IReadOnlyList<string>> Kinds = new Dictionary<string, IReadOnlyList<string>>
    {
        [PrintFile] = ["stl", "3mf", "step"],
        [Evidence] = ["png", "jpeg", "pdf"],
    };
}

/// <summary>Client báo đã tải lên xong; phát lệnh kiểm quarantine.</summary>
/// <param name="UploadId">Upload.</param>
public sealed record FileUploadCompleted(Guid UploadId) : IDomainEvent;

/// <summary>File đạt kiểm và dùng được.</summary>
/// <param name="UploadId">Upload.</param>
/// <param name="Size">Dung lượng thật.</param>
/// <param name="Sha256">SHA-256 (hex thường).</param>
public sealed record FileUploadAccepted(Guid UploadId, long Size, string Sha256) : IDomainEvent;

/// <summary>File không đạt kiểm.</summary>
/// <param name="UploadId">Upload.</param>
/// <param name="Reason">Lý do.</param>
public sealed record FileUploadRejected(Guid UploadId, string Reason) : IDomainEvent;

/// <summary>Một lần tải file in hoặc tệp căn cứ (<see cref="UploadPurposes"/>) qua presigned PUT vào <c>quarantine/</c> (spec §7.1, BRD §4.2): chỉ dùng được khi
/// <see cref="Status"/> là <see cref="UploadStatuses.Ready"/>.</summary>
/// <remarks>pending → scanning (client báo xong) → ready | rejected. Key lưu trữ suy ra từ Id, không nhận từ client.</remarks>
public sealed class FileUpload : AggregateRoot<Guid>
{
    /// <summary>Dung lượng tối đa (100 MiB); clamd <c>StreamMaxLength</c> phải ≥ giá trị này.</summary>
    public const long MaxBytes = 100L * 1024 * 1024;

    /// <summary>Độ dài tối đa của tên file gốc.</summary>
    public const int FileNameMaxLength = 255;

    FileUpload(Guid id) : base(id) { }

    /// <summary>Mục đích (<see cref="UploadPurposes"/>).</summary>
    public string Purpose { get; private set; } = UploadPurposes.PrintFile;

    /// <summary>Tên file gốc (chỉ để hiển thị/tải về, không dùng làm key).</summary>
    public string FileName { get; private set; } = "";

    /// <summary>Content-Type client phải gửi khi PUT (nằm trong chữ ký).</summary>
    public string ContentType { get; private set; } = "";

    /// <summary>Loại đã khai, đối chiếu với định dạng thật khi kiểm.</summary>
    public string Kind { get; private set; } = "";

    /// <summary>Dung lượng đã khai (byte).</summary>
    public long DeclaredSize { get; private set; }

    /// <summary>Trạng thái (<see cref="UploadStatuses"/>).</summary>
    public string Status { get; private set; } = UploadStatuses.Pending;

    /// <summary>Lý do từ chối khi <see cref="UploadStatuses.Rejected"/>.</summary>
    public string? RejectReason { get; private set; }

    /// <summary>SHA-256 (hex thường) khi <see cref="UploadStatuses.Ready"/>.</summary>
    public string? Sha256 { get; private set; }

    /// <summary>Người xin upload (<c>sub</c>).</summary>
    public string CreatedBy { get; private set; } = "";

    /// <summary>Lúc tạo.</summary>
    public DateTimeOffset CreatedAt { get; private set; }

    /// <summary>Lúc đổi trạng thái gần nhất.</summary>
    public DateTimeOffset UpdatedAt { get; private set; }

    /// <summary>Phiên bản (cột <c>version</c>).</summary>
    public long Version { get; private set; }

    /// <summary>Key client tải lên.</summary>
    public string QuarantineKey => $"quarantine/{Id}";

    /// <summary>Key dùng được sau khi đạt.</summary>
    public string ReadyKey => $"files/{Id}";

    /// <summary>Tạo upload chờ client tải lên.</summary>
    /// <param name="purpose">Mục đích (<see cref="UploadPurposes"/>).</param>
    /// <param name="fileName">Tên file gốc, 1..<see cref="FileNameMaxLength"/> ký tự, không chứa ký tự điều khiển hay '/', '\'.</param>
    /// <param name="contentType">Content-Type đã khai.</param>
    /// <param name="kind">Loại suy từ <paramref name="contentType"/>; <c>null</c> = không hỗ trợ.</param>
    /// <param name="size">Dung lượng khai, 1..<see cref="MaxBytes"/>.</param>
    /// <param name="createdBy">Người xin.</param>
    /// <param name="now">Thời điểm.</param>
    /// <returns>Upload mới; lỗi <see cref="UploadErrors.PurposeInvalid"/>, <see cref="UploadErrors.FileNameInvalid"/>,
    /// <see cref="UploadErrors.TypeNotAllowed"/>, <see cref="UploadErrors.SizeInvalid"/>.</returns>
    public static Result<FileUpload> Create(string purpose, string fileName, string contentType, string? kind, long size, string createdBy, DateTimeOffset now)
    {
        if (purpose is null || !UploadPurposes.Kinds.TryGetValue(purpose, out var kinds))
            return UploadErrors.PurposeInvalid;
        if (string.IsNullOrWhiteSpace(fileName) || fileName.Length > FileNameMaxLength || fileName.Any(c => char.IsControl(c) || c is '/' or '\\'))
            return UploadErrors.FileNameInvalid;
        if (kind is null || !kinds.Contains(kind))
            return UploadErrors.TypeNotAllowed;
        if (size is <= 0 or > MaxBytes)
            return UploadErrors.SizeInvalid;
        return new FileUpload(Guid.CreateVersion7(now))
        {
            Purpose = purpose, FileName = fileName, ContentType = contentType, Kind = kind, DeclaredSize = size,
            CreatedBy = createdBy, CreatedAt = now, UpdatedAt = now,
        };
    }

    /// <summary>Ghi nhận client đã tải xong, chuyển sang kiểm.</summary>
    /// <param name="now">Thời điểm.</param>
    /// <returns>Thành công (gọi lại khi đang kiểm cũng thành công, không phát lại sự kiện); lỗi <see cref="UploadErrors.AlreadyInspected"/>.</returns>
    public Result Complete(DateTimeOffset now)
    {
        if (Status == UploadStatuses.Scanning)
            return Result.Success();
        if (Status != UploadStatuses.Pending)
            return UploadErrors.AlreadyInspected;
        Status = UploadStatuses.Scanning;
        UpdatedAt = now;
        Raise(new FileUploadCompleted(Id));
        return Result.Success();
    }

    /// <summary>Ghi kết quả kiểm.</summary>
    /// <param name="rejectReason">Lý do từ chối; <c>null</c> = đạt.</param>
    /// <param name="size">Dung lượng thật khi đạt.</param>
    /// <param name="sha256">SHA-256 khi đạt.</param>
    /// <param name="now">Thời điểm.</param>
    /// <returns><c>false</c> nếu không ở trạng thái kiểm (message giao lại sau khi đã ghi) — không đổi gì.</returns>
    public bool RecordInspection(string? rejectReason, long size, string? sha256, DateTimeOffset now)
    {
        if (Status != UploadStatuses.Scanning)
            return false;
        UpdatedAt = now;
        if (rejectReason is null)
        {
            Status = UploadStatuses.Ready;
            Sha256 = sha256;
            Raise(new FileUploadAccepted(Id, size, sha256!));
        }
        else
        {
            Status = UploadStatuses.Rejected;
            RejectReason = rejectReason;
            Raise(new FileUploadRejected(Id, rejectReason));
        }
        return true;
    }
}
