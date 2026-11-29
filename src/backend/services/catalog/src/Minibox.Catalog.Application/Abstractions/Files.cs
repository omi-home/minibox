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

    /// <summary>Tải mọi file số của sản phẩm (kèm hồ sơ nguồn, giấy phép) để kiểm quyền khi gửi duyệt.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>File của sản phẩm (rỗng nếu không có).</returns>
    Task<IReadOnlyList<DigitalFile>> ListByProductAsync(Guid productId, CancellationToken cancellationToken = default);
}

/// <summary>Hồ sơ nguồn của file và ba quyền tách riêng (request và view).</summary>
/// <param name="Kind">Loại nguồn: <c>own</c>, <c>commissioned</c>, <c>licensed</c>, <c>free</c>.</param>
/// <param name="Owner">Chủ sở hữu/tác giả; bắt buộc khi không phải <c>own</c>.</param>
/// <param name="SourceUrl">URL nguồn (http/https).</param>
/// <param name="License">Giấy phép nguồn; bắt buộc khi không phải <c>own</c>.</param>
/// <param name="EvidenceUploadId">Upload mục đích <c>evidence</c> đã <c>ready</c>: bằng chứng giấy phép tại thời điểm nhận.</param>
/// <param name="ValidUntil">Hết hạn quyền; <c>null</c> = vô thời hạn.</param>
/// <param name="Scope">Phạm vi quyền.</param>
/// <param name="Attribution">Ghi công nguồn yêu cầu; <c>null</c> = không yêu cầu.</param>
/// <param name="PrintForSale">Quyền in sản phẩm để bán.</param>
/// <param name="DistributeFile">Quyền phân phối file.</param>
/// <param name="GrantBuyerPrintForSale">Quyền cấp cho người mua in ra bán.</param>
/// <param name="ShareAlike">Nguồn buộc chia sẻ tương tự.</param>
public sealed record FileSourceDto(string Kind, string? Owner, string? SourceUrl, string? License, Guid? EvidenceUploadId, DateOnly? ValidUntil,
    string? Scope, string? Attribution, bool PrintForSale, bool DistributeFile, bool GrantBuyerPrintForSale, bool ShareAlike);

/// <summary>Giấy phép bán kèm file (request và view).</summary>
/// <param name="Kind"><c>personal</c> hoặc <c>commercial</c> (người mua được in ra bán).</param>
/// <param name="ForbidRedistribution">Cấm bán/chia sẻ lại file gốc (điều khoản mặc định).</param>
/// <param name="IncludeAttribution">Kèm ghi công nguồn.</param>
public sealed record SaleLicenseDto(string Kind, bool ForbidRedistribution, bool IncludeAttribution);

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
/// <param name="Source">Hồ sơ nguồn; <c>null</c> = chưa khai.</param>
/// <param name="License">Giấy phép bán kèm file; <c>null</c> = không bán file.</param>
public sealed record DigitalFileView(Guid Id, Guid ProductId, Guid? VariantId, string Name, long Version, FileVersionView[] Versions,
    FileSourceDto? Source, SaleLicenseDto? License);

/// <summary>Port đọc file số (phía query).</summary>
public interface IDigitalFileReadService
{
    /// <summary>Đọc các file số của sản phẩm.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>File theo thứ tự tạo, kèm phiên bản.</returns>
    Task<DigitalFileView[]> ListByProductAsync(Guid productId, CancellationToken cancellationToken = default);
}
