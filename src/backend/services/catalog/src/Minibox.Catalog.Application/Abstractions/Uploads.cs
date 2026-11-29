using Minibox.BuildingBlocks.Application;
using Minibox.Catalog.Domain.Aggregates.Uploads;

namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Bucket S3 của catalog (spec §7.1); credential của catalog chỉ có quyền trên các bucket này.</summary>
public static class CatalogBuckets
{
    /// <summary>File in, riêng tư; chỉ truy cập qua presigned URL.</summary>
    public const string Files = "catalog-files";

    /// <summary>Tệp căn cứ (tuyên bố an toàn, nguồn quyền), riêng tư.</summary>
    public const string Evidence = "catalog-evidence";

    /// <summary>Bucket theo mục đích upload.</summary>
    /// <param name="purpose">Mục đích (<see cref="UploadPurposes"/>).</param>
    /// <returns>Tên bucket.</returns>
    public static string Of(string purpose) => purpose == UploadPurposes.Evidence ? Evidence : Files;
}

/// <summary>Repository của <see cref="FileUpload"/>.</summary>
public interface IFileUploadRepository : IRepository<FileUpload, Guid>;

/// <summary>Trạng thái upload cho trang quản trị.</summary>
/// <param name="Id">Id.</param>
/// <param name="Purpose">Mục đích: <c>print_file</c> hoặc <c>evidence</c>.</param>
/// <param name="FileName">Tên file gốc.</param>
/// <param name="ContentType">Content-Type đã khai.</param>
/// <param name="Size">Dung lượng đã khai (byte).</param>
/// <param name="Status">Trạng thái: <c>pending</c>, <c>scanning</c>, <c>ready</c>, <c>rejected</c>.</param>
/// <param name="RejectReason">Lý do từ chối: <c>missing</c>, <c>size_mismatch</c>, <c>format_mismatch</c>, <c>infected</c>.</param>
/// <param name="Sha256">SHA-256 (hex thường) khi <c>ready</c>.</param>
/// <param name="CreatedAt">Lúc tạo.</param>
public sealed record FileUploadView(Guid Id, string Purpose, string FileName, string ContentType, long Size, string Status, string? RejectReason, string? Sha256,
    DateTimeOffset CreatedAt);

/// <summary>Port đọc upload (phía query).</summary>
public interface IFileUploadReadService
{
    /// <summary>Đọc một upload.</summary>
    /// <param name="id">Id.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Trạng thái, hoặc <c>null</c> nếu không có.</returns>
    Task<FileUploadView?> GetAsync(Guid id, CancellationToken cancellationToken = default);
}
