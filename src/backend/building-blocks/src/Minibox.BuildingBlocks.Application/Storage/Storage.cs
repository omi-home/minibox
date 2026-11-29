namespace Minibox.BuildingBlocks.Application.Storage;

/// <summary>Port kho object (SeaweedFS qua API S3, spec §7.1); mỗi service chỉ có credential trên bucket của mình.</summary>
public interface IObjectStorage
{
    /// <summary>Sinh presigned PUT: client tải thẳng lên kho, không đi qua service; <c>Content-Type</c> nằm trong chữ ký.</summary>
    /// <param name="bucket">Bucket của service.</param>
    /// <param name="key">Key đích (prefix <c>quarantine/</c>).</param>
    /// <param name="contentType">Loại client phải gửi đúng trong header <c>Content-Type</c>.</param>
    /// <param name="expiresAt">Hết hạn URL.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>URL tuyệt đối trên địa chỉ công khai của kho.</returns>
    Task<Uri> PresignPutAsync(string bucket, string key, string contentType, DateTimeOffset expiresAt, CancellationToken cancellationToken = default);

    /// <summary>Đọc dung lượng object.</summary>
    /// <param name="bucket">Bucket.</param>
    /// <param name="key">Key.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Số byte, hoặc <c>null</c> nếu không có object.</returns>
    Task<long?> SizeAsync(string bucket, string key, CancellationToken cancellationToken = default);

    /// <summary>Mở luồng đọc nội dung object; người gọi dispose.</summary>
    /// <param name="bucket">Bucket.</param>
    /// <param name="key">Key đã có.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Luồng nội dung.</returns>
    Task<Stream> OpenReadAsync(string bucket, string key, CancellationToken cancellationToken = default);

    /// <summary>Chuyển object sang key khác trong cùng bucket (copy rồi xoá bản gốc).</summary>
    /// <param name="bucket">Bucket.</param>
    /// <param name="fromKey">Key nguồn.</param>
    /// <param name="toKey">Key đích.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Task hoàn tất khi đã chuyển.</returns>
    Task MoveAsync(string bucket, string fromKey, string toKey, CancellationToken cancellationToken = default);

    /// <summary>Ghi object (ghi đè nếu đã có); dùng cho file do service tự sinh, không phải file client gửi.</summary>
    /// <param name="bucket">Bucket.</param>
    /// <param name="key">Key đích.</param>
    /// <param name="content">Nội dung.</param>
    /// <param name="contentType">Content-Type lưu kèm object (kho trả lại khi đọc).</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Task hoàn tất khi đã ghi.</returns>
    Task PutAsync(string bucket, string key, byte[] content, string contentType, CancellationToken cancellationToken = default);

    /// <summary>Xoá object (không có thì thôi).</summary>
    /// <param name="bucket">Bucket.</param>
    /// <param name="key">Key.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Task hoàn tất khi đã xoá.</returns>
    Task DeleteAsync(string bucket, string key, CancellationToken cancellationToken = default);
}

/// <summary>Kết quả quét mã độc.</summary>
/// <param name="Clean">Không phát hiện gì.</param>
/// <param name="Signature">Tên chữ ký khi phát hiện; <c>null</c> khi sạch.</param>
public sealed record ScanVerdict(bool Clean, string? Signature);

/// <summary>Port quét mã độc (ClamAV, fake cho dev/test).</summary>
public interface IMalwareScanner
{
    /// <summary>Quét toàn bộ luồng.</summary>
    /// <param name="content">Nội dung, đọc tới hết.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Kết quả quét.</returns>
    /// <exception cref="IOException">Bộ quét không dùng được (lỗi hạ tầng, gọi lại sau).</exception>
    Task<ScanVerdict> ScanAsync(Stream content, CancellationToken cancellationToken = default);
}

/// <summary>Message yêu cầu kiểm file vừa tải vào quarantine (phát qua outbox vào queue cục bộ bền, <c>InspectUploadsLocally</c>).</summary>
/// <remarks>Handler Wolverine gửi lệnh do <see cref="UploadInspectionCommand"/> của service dựng qua Mediator; lỗi hạ tầng (ClamAV/kho tạm sập) thì ném để Wolverine thử lại.</remarks>
/// <param name="UploadId">Upload cần kiểm.</param>
public sealed record InspectUpload(Guid UploadId);

/// <summary>Cách service dựng lệnh Mediator kiểm upload của mình (handler đặt trong <c>{svc}.Application.Features</c>); đăng ký singleton ở <c>ApplicationSetup</c>.</summary>
/// <param name="Create">Dựng lệnh từ Id upload.</param>
public sealed record UploadInspectionCommand(Func<Guid, ICommand> Create);
