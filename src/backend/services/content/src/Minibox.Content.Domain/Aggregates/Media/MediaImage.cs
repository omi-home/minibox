using Minibox.BuildingBlocks.Domain;
using Minibox.Content.Domain.Errors;

namespace Minibox.Content.Domain.Aggregates.Media;

/// <summary>Trạng thái ảnh (giá trị cột <c>media_image.status</c>).</summary>
public static class MediaStatuses
{
    /// <summary>Đã cấp presigned PUT, chờ client tải lên và báo xong.</summary>
    public const string Pending = "pending";

    /// <summary>Client báo xong, đang kiểm (định dạng thật, ClamAV) và xử lý ảnh.</summary>
    public const string Processing = "processing";

    /// <summary>Đã sinh các bản công khai; dùng được.</summary>
    public const string Ready = "ready";

    /// <summary>Không đạt kiểm hoặc không giải mã được; không dùng được.</summary>
    public const string Rejected = "rejected";
}

/// <summary>Một bản công khai đã xử lý: mã hoá lại, không metadata, tên theo hash nội dung.</summary>
/// <param name="Width">Chiều rộng (px).</param>
/// <param name="Height">Chiều cao (px).</param>
/// <param name="Format">Định dạng: <c>avif</c>, <c>webp</c>, <c>jpeg</c>.</param>
/// <param name="Key">Key ở bucket <c>content-media</c>: <c>public/{sha256}.{đuôi}</c>.</param>
/// <param name="Size">Dung lượng (byte).</param>
public sealed record MediaRendition(int Width, int Height, string Format, string Key, long Size);

/// <summary>Client báo đã tải lên xong; phát lệnh kiểm + xử lý.</summary>
/// <param name="MediaId">Ảnh.</param>
public sealed record MediaUploadCompleted(Guid MediaId) : IDomainEvent;

/// <summary>Ảnh đã xử lý xong và dùng được.</summary>
/// <param name="MediaId">Ảnh.</param>
/// <param name="Renditions">Số bản công khai đã sinh.</param>
public sealed record MediaImageReady(Guid MediaId, int Renditions) : IDomainEvent;

/// <summary>Ảnh bị từ chối.</summary>
/// <param name="MediaId">Ảnh.</param>
/// <param name="Reason">Lý do.</param>
public sealed record MediaImageRejected(Guid MediaId, string Reason) : IDomainEvent;

/// <summary>Ảnh công khai (spec §7.1, BRD §5.1): tải qua presigned PUT vào <c>quarantine/</c>, kiểm định dạng thật + ClamAV, rồi mã hoá lại bằng libvips
/// thành nhiều kích thước (AVIF/WebP/JPEG) không EXIF/GPS, tên theo hash nội dung ở <c>public/</c>. Bản gốc giữ riêng ở <c>originals/</c>.</summary>
/// <remarks>pending → processing (client báo xong) → ready | rejected. Key suy ra từ Id, không nhận từ client; chỉ <c>public/</c> ra ngoài qua Caddy.</remarks>
public sealed class MediaImage : AggregateRoot<Guid>
{
    /// <summary>Dung lượng tối đa của ảnh gốc (20 MiB).</summary>
    public const long MaxBytes = 20L * 1024 * 1024;

    /// <summary>Độ dài tối đa của tên file gốc.</summary>
    public const int FileNameMaxLength = 255;

    /// <summary>Loại ảnh gốc nhận (theo <c>FileSignatures</c>).</summary>
    public static readonly IReadOnlyList<string> Kinds = ["png", "jpeg", "webp"];

    readonly List<MediaRendition> _renditions = [];

    MediaImage(Guid id) : base(id) { }

    /// <summary>Tên file gốc (chỉ hiển thị).</summary>
    public string FileName { get; private set; } = "";

    /// <summary>Loại đã khai, đối chiếu với định dạng thật khi kiểm.</summary>
    public string Kind { get; private set; } = "";

    /// <summary>Dung lượng đã khai (byte).</summary>
    public long DeclaredSize { get; private set; }

    /// <summary>Trạng thái (<see cref="MediaStatuses"/>).</summary>
    public string Status { get; private set; } = MediaStatuses.Pending;

    /// <summary>Lý do từ chối khi <see cref="MediaStatuses.Rejected"/>.</summary>
    public string? RejectReason { get; private set; }

    /// <summary>SHA-256 (hex thường) của ảnh gốc khi đạt kiểm.</summary>
    public string? Sha256 { get; private set; }

    /// <summary>Chiều rộng ảnh gốc (đã xoay theo EXIF) khi <see cref="MediaStatuses.Ready"/>.</summary>
    public int? Width { get; private set; }

    /// <summary>Chiều cao ảnh gốc (đã xoay theo EXIF) khi <see cref="MediaStatuses.Ready"/>.</summary>
    public int? Height { get; private set; }

    /// <summary>Người tải (<c>sub</c>).</summary>
    public string CreatedBy { get; private set; } = "";

    /// <summary>Lúc tạo.</summary>
    public DateTimeOffset CreatedAt { get; private set; }

    /// <summary>Lúc đổi trạng thái gần nhất.</summary>
    public DateTimeOffset UpdatedAt { get; private set; }

    /// <summary>Phiên bản (cột <c>version</c>).</summary>
    public long Version { get; private set; }

    /// <summary>Các bản công khai (rỗng khi chưa <see cref="MediaStatuses.Ready"/>).</summary>
    public IReadOnlyList<MediaRendition> Renditions => _renditions;

    /// <summary>Key client tải lên.</summary>
    public string QuarantineKey => $"quarantine/{Id}";

    /// <summary>Key bản gốc sau khi đạt kiểm (riêng tư, để xử lý lại).</summary>
    public string OriginalKey => $"originals/{Id}";

    /// <summary>Tạo ảnh chờ client tải lên.</summary>
    /// <param name="fileName">Tên file gốc, 1..<see cref="FileNameMaxLength"/> ký tự, không ký tự điều khiển hay '/', '\'.</param>
    /// <param name="kind">Loại suy từ Content-Type; <c>null</c> = không hỗ trợ.</param>
    /// <param name="size">Dung lượng khai, 1..<see cref="MaxBytes"/>.</param>
    /// <param name="createdBy">Người tải.</param>
    /// <param name="now">Thời điểm.</param>
    /// <returns>Ảnh mới; lỗi <see cref="MediaErrors.FileNameInvalid"/>, <see cref="MediaErrors.TypeNotAllowed"/>, <see cref="MediaErrors.SizeInvalid"/>.</returns>
    public static Result<MediaImage> Create(string fileName, string? kind, long size, string createdBy, DateTimeOffset now)
    {
        if (string.IsNullOrWhiteSpace(fileName) || fileName.Length > FileNameMaxLength || fileName.Any(c => char.IsControl(c) || c is '/' or '\\'))
            return MediaErrors.FileNameInvalid;
        if (kind is null || !Kinds.Contains(kind))
            return MediaErrors.TypeNotAllowed;
        if (size is <= 0 or > MaxBytes)
            return MediaErrors.SizeInvalid;
        return new MediaImage(Guid.CreateVersion7(now)) { FileName = fileName, Kind = kind, DeclaredSize = size, CreatedBy = createdBy, CreatedAt = now, UpdatedAt = now };
    }

    /// <summary>Ghi nhận client đã tải xong, chuyển sang kiểm + xử lý.</summary>
    /// <param name="now">Thời điểm.</param>
    /// <returns>Thành công (gọi lại khi đang xử lý cũng thành công, không phát lại sự kiện); lỗi <see cref="MediaErrors.AlreadyProcessed"/>.</returns>
    public Result Complete(DateTimeOffset now)
    {
        if (Status == MediaStatuses.Processing)
            return Result.Success();
        if (Status != MediaStatuses.Pending)
            return MediaErrors.AlreadyProcessed;
        Status = MediaStatuses.Processing;
        UpdatedAt = now;
        Raise(new MediaUploadCompleted(Id));
        return Result.Success();
    }

    /// <summary>Ghi kết quả xử lý thành công.</summary>
    /// <param name="sha256">SHA-256 ảnh gốc.</param>
    /// <param name="width">Chiều rộng ảnh gốc.</param>
    /// <param name="height">Chiều cao ảnh gốc.</param>
    /// <param name="renditions">Các bản công khai (ít nhất một).</param>
    /// <param name="now">Thời điểm.</param>
    /// <returns><c>false</c> nếu không ở trạng thái xử lý (message giao lại) — không đổi gì.</returns>
    public bool MarkReady(string sha256, int width, int height, IReadOnlyList<MediaRendition> renditions, DateTimeOffset now)
    {
        if (Status != MediaStatuses.Processing || renditions.Count == 0)
            return false;
        (Status, Sha256, Width, Height, UpdatedAt) = (MediaStatuses.Ready, sha256, width, height, now);
        _renditions.AddRange(renditions);
        Raise(new MediaImageReady(Id, renditions.Count));
        return true;
    }

    /// <summary>Ghi từ chối.</summary>
    /// <param name="reason">Lý do (kiểm quarantine, hoặc <c>undecodable</c>/<c>too_large</c> khi xử lý ảnh).</param>
    /// <param name="now">Thời điểm.</param>
    /// <returns><c>false</c> nếu không ở trạng thái xử lý — không đổi gì.</returns>
    public bool Reject(string reason, DateTimeOffset now)
    {
        if (Status != MediaStatuses.Processing)
            return false;
        (Status, RejectReason, UpdatedAt) = (MediaStatuses.Rejected, reason, now);
        Raise(new MediaImageRejected(Id, reason));
        return true;
    }
}
