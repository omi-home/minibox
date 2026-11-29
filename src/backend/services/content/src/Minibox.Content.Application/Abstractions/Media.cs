using Minibox.BuildingBlocks.Application;
using Minibox.Content.Domain.Aggregates.Media;

namespace Minibox.Content.Application.Abstractions;

/// <summary>Mã quyền của service content (seed ở migration identity <c>0007</c>). Command khai báo qua <c>IRequirePermission</c>; thiếu quyền pipeline trả 403.</summary>
public static class ContentPermissions
{
    /// <summary>Tải và quản lý media công khai.</summary>
    public const string MediaManage = "content.media.manage";
}

/// <summary>Kho media công khai.</summary>
public static class ContentMedia
{
    /// <summary>Bucket của content; chỉ prefix <see cref="PublicPrefix"/> đọc được ẩn danh (Caddy <c>/media/*</c>).</summary>
    public const string Bucket = "content-media";

    /// <summary>Prefix các bản công khai; key = <c>public/{sha256 nội dung}.{đuôi}</c>, URL công khai <c>/media/{sha256}.{đuôi}</c>.</summary>
    public const string PublicPrefix = "public/";

    /// <summary>Các chiều rộng sinh sẵn (px), không phóng to quá ảnh gốc.</summary>
    public static readonly IReadOnlyList<int> Widths = [320, 640, 1024, 1600];

    /// <summary>Số điểm ảnh tối đa của ảnh gốc (chặn ảnh nén cực mạnh làm cạn bộ nhớ khi giải mã).</summary>
    public const long MaxPixels = 50_000_000;
}

/// <summary>Một bản ảnh đã mã hoá lại.</summary>
/// <param name="Width">Chiều rộng (px).</param>
/// <param name="Height">Chiều cao (px).</param>
/// <param name="Format"><c>avif</c>, <c>webp</c> hoặc <c>jpeg</c>.</param>
/// <param name="Extension">Đuôi file (<c>avif</c>, <c>webp</c>, <c>jpg</c>).</param>
/// <param name="ContentType">Content-Type.</param>
/// <param name="Content">Nội dung, không còn metadata (EXIF/GPS, XMP, IPTC, ICC).</param>
public sealed record EncodedImage(int Width, int Height, string Format, string Extension, string ContentType, byte[] Content);

/// <summary>Kết quả xử lý ảnh gốc.</summary>
/// <param name="RejectReason"><c>undecodable</c>, <c>too_large</c>; <c>null</c> = thành công.</param>
/// <param name="Width">Chiều rộng ảnh gốc sau khi xoay theo EXIF.</param>
/// <param name="Height">Chiều cao ảnh gốc sau khi xoay theo EXIF.</param>
/// <param name="Renditions">Các bản theo mỗi chiều rộng × định dạng.</param>
public sealed record ProcessedImage(string? RejectReason, int Width, int Height, IReadOnlyList<EncodedImage> Renditions)
{
    /// <summary>Ảnh không giải mã được.</summary>
    public const string RejectUndecodable = "undecodable";

    /// <summary>Ảnh vượt <see cref="ContentMedia.MaxPixels"/>.</summary>
    public const string RejectTooLarge = "too_large";
}

/// <summary>Port xử lý ảnh (libvips): xoay theo EXIF, thu nhỏ, mã hoá lại AVIF/WebP/JPEG, bỏ toàn bộ metadata.</summary>
public interface IImageProcessor
{
    /// <summary>Sinh các bản công khai từ ảnh gốc.</summary>
    /// <param name="original">Nội dung ảnh gốc (đã đạt kiểm định dạng + ClamAV).</param>
    /// <param name="widths">Chiều rộng cần sinh; chiều rộng lớn hơn ảnh gốc thì gộp về chiều rộng gốc.</param>
    /// <returns>Kết quả; ảnh hỏng/quá lớn trả <see cref="ProcessedImage.RejectReason"/> thay vì ném.</returns>
    ProcessedImage Process(byte[] original, IReadOnlyList<int> widths);
}

/// <summary>Repository của <see cref="MediaImage"/>.</summary>
public interface IMediaImageRepository : IRepository<MediaImage, Guid>;

/// <summary>Bản công khai cho quản trị/BFF.</summary>
/// <param name="Width">Chiều rộng (px).</param>
/// <param name="Height">Chiều cao (px).</param>
/// <param name="Format">Định dạng.</param>
/// <param name="Path">Đường dẫn công khai qua Caddy: <c>/media/{sha256}.{đuôi}</c>.</param>
/// <param name="Size">Dung lượng (byte).</param>
public sealed record MediaRenditionView(int Width, int Height, string Format, string Path, long Size);

/// <summary>Ảnh cho quản trị.</summary>
/// <param name="Id">Id.</param>
/// <param name="FileName">Tên file gốc.</param>
/// <param name="Status">Trạng thái (<c>pending</c>, <c>processing</c>, <c>ready</c>, <c>rejected</c>).</param>
/// <param name="RejectReason">Lý do từ chối.</param>
/// <param name="Width">Chiều rộng gốc.</param>
/// <param name="Height">Chiều cao gốc.</param>
/// <param name="Renditions">Các bản công khai theo chiều rộng tăng dần.</param>
public sealed record MediaImageView(Guid Id, string FileName, string Status, string? RejectReason, int? Width, int? Height, MediaRenditionView[] Renditions);

/// <summary>Port đọc ảnh (phía query).</summary>
public interface IMediaReadService
{
    /// <summary>Đọc một ảnh.</summary>
    /// <param name="id">Ảnh.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Ảnh, hoặc <c>null</c> nếu không có.</returns>
    Task<MediaImageView?> GetAsync(Guid id, CancellationToken cancellationToken = default);
}
