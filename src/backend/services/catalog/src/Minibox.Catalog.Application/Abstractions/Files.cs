using Minibox.BuildingBlocks.Application;
using Minibox.Catalog.Domain.Aggregates.Files;

namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Repository của <see cref="DigitalFile"/>.</summary>
public interface IDigitalFileRepository : IRepository<DigitalFile, Guid>
{
    /// <summary>Kiểm upload đã là nội dung của một phiên bản file nào chưa.</summary>
    /// <param name="uploadId">Upload.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns><c>true</c> nếu đã dùng.</returns>
    Task<bool> UploadUsedAsync(Guid uploadId, CancellationToken cancellationToken = default);
}

/// <summary>Phiên bản file cho trang quản trị.</summary>
/// <param name="Number">Số phiên bản.</param>
/// <param name="UploadId">Upload chứa nội dung.</param>
/// <param name="Sha256">SHA-256 (hex thường).</param>
/// <param name="Size">Dung lượng (byte).</param>
/// <param name="Kind">Định dạng thật.</param>
/// <param name="FileName">Tên file gốc.</param>
/// <param name="CreatedBy">Người thêm.</param>
/// <param name="CreatedAt">Lúc thêm.</param>
public sealed record FileVersionView(int Number, Guid UploadId, string Sha256, long Size, string Kind, string FileName, string CreatedBy, DateTimeOffset CreatedAt);

/// <summary>File số cho trang quản trị.</summary>
/// <param name="Id">Id.</param>
/// <param name="ProductId">Sản phẩm liên kết.</param>
/// <param name="VariantId">Biến thể liên kết; <c>null</c> = cả sản phẩm.</param>
/// <param name="Name">Tên.</param>
/// <param name="Version">Phiên bản bản ghi để gửi lại khi thêm phiên bản file.</param>
/// <param name="Versions">Phiên bản file theo số tăng dần.</param>
public sealed record DigitalFileView(Guid Id, Guid ProductId, Guid? VariantId, string Name, long Version, FileVersionView[] Versions);

/// <summary>Port đọc file số (phía query).</summary>
public interface IDigitalFileReadService
{
    /// <summary>Đọc các file số của sản phẩm.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>File theo thứ tự tạo, kèm phiên bản.</returns>
    Task<DigitalFileView[]> ListByProductAsync(Guid productId, CancellationToken cancellationToken = default);
}
