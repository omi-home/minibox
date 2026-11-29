namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Đoạn văn bản theo locale (request/response; Api không dùng kiểu Domain).</summary>
/// <param name="Locale">Mã BCP 47.</param>
/// <param name="Text">Nội dung.</param>
public sealed record LocalizedTextDto(string Locale, string Text);

/// <summary>Tuyên bố an toàn (request và trang quản trị).</summary>
/// <param name="Kind">Loại: <c>aquatic_safety</c> hoặc <c>material</c>.</param>
/// <param name="EvidenceUploadId">Upload tệp căn cứ (mục đích <c>evidence</c>, đã <c>ready</c>).</param>
/// <param name="Statements">Nội dung theo locale, có <c>vi</c>.</param>
public sealed record SafetyClaimDto(string Kind, Guid EvidenceUploadId, LocalizedTextDto[] Statements);

/// <summary>Hồ sơ an toàn của sản phẩm cho trang quản trị: mọi locale.</summary>
/// <param name="RequiresSafetyInfo">Nhóm bắt buộc thông tin sử dụng/an toàn.</param>
/// <param name="Warnings">Cảnh báo chung của nhóm.</param>
/// <param name="Usage">Thông tin sử dụng/an toàn của sản phẩm.</param>
/// <param name="Claims">Tuyên bố theo thứ tự hiển thị.</param>
public sealed record ProductSafetyAdminView(bool RequiresSafetyInfo, LocalizedTextDto[] Warnings, LocalizedTextDto[] Usage, SafetyClaimDto[] Claims);

/// <summary>Port đọc hồ sơ an toàn (phía query).</summary>
public interface IProductSafetyReadService
{
    /// <summary>Đọc hồ sơ an toàn của sản phẩm kèm cảnh báo của nhóm.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="publishedOnly">Chỉ sản phẩm <c>published</c> (trang shop).</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Mọi locale; <c>null</c> nếu không có (hoặc chưa xuất bản khi <paramref name="publishedOnly"/>).</returns>
    Task<ProductSafetyAdminView?> GetAsync(Guid productId, bool publishedOnly, CancellationToken cancellationToken = default);
}
