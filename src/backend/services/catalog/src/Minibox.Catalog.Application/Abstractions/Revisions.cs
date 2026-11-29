using Minibox.BuildingBlocks.Application;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Repository của <see cref="ProductRevision"/>.</summary>
public interface IProductRevisionRepository : IRepository<ProductRevision, Guid>
{
    /// <summary>Nạp bản sửa chưa áp dụng của sản phẩm (draft, in_review hoặc rejected).</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Bản sửa đang mở, hoặc <c>null</c>.</returns>
    Task<ProductRevision?> GetOpenAsync(Guid productId, CancellationToken cancellationToken = default);
}

/// <summary>Khác biệt giá của một biến thể giữa bản đang bán và bản sửa.</summary>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Sku">SKU.</param>
/// <param name="Current">Giá đang bán; <c>null</c> nếu chưa có.</param>
/// <param name="Proposed">Giá trong bản sửa.</param>
public sealed record PriceDiff(Guid VariantId, string Sku, long? Current, long Proposed);

/// <summary>Khác biệt thông tin an toàn giữa bản đang bán và bản sửa.</summary>
/// <param name="CurrentUsage">Thông tin sử dụng đang bán.</param>
/// <param name="ProposedUsage">Thông tin sử dụng trong bản sửa.</param>
/// <param name="CurrentClaims">Tuyên bố đang bán.</param>
/// <param name="ProposedClaims">Tuyên bố trong bản sửa.</param>
public sealed record SafetyDiff(LocalizedTextDto[] CurrentUsage, LocalizedTextDto[] ProposedUsage, SafetyClaimDto[] CurrentClaims, SafetyClaimDto[] ProposedClaims);

/// <summary>Bản sửa đang mở kèm khác biệt với bản đang bán (trang quản trị).</summary>
/// <param name="Id">Bản sửa.</param>
/// <param name="Status">Trạng thái (<see cref="RevisionStatuses"/>).</param>
/// <param name="CreatedBy">Người tạo.</param>
/// <param name="RejectReason">Lý do từ chối gần nhất.</param>
/// <param name="Version">Phiên bản để gửi lại khi gửi duyệt/duyệt.</param>
/// <param name="Prices">Giá khác biệt theo biến thể.</param>
/// <param name="Safety">Thông tin an toàn khác biệt; <c>null</c> nếu bản sửa không đổi.</param>
public sealed record ProductRevisionDiff(Guid Id, string Status, string CreatedBy, string? RejectReason, long Version, PriceDiff[] Prices, SafetyDiff? Safety);

/// <summary>Port đọc bản sửa (phía query).</summary>
public interface IProductRevisionReadService
{
    /// <summary>Đọc bản sửa đang mở của sản phẩm kèm khác biệt với bản đang bán.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Khác biệt; <c>null</c> nếu sản phẩm không có bản sửa đang mở.</returns>
    Task<ProductRevisionDiff?> GetOpenDiffAsync(Guid productId, CancellationToken cancellationToken = default);
}
