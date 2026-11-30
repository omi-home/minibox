using Minibox.BuildingBlocks.Application;
using Minibox.Catalog.Application.Features.Products;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Repository của <see cref="Product"/>.</summary>
public interface IProductRepository : IRepository<Product, Guid>
{
    /// <summary>Kiểm có slug nào trong <paramref name="texts"/> đã được sản phẩm khác dùng ở cùng locale.</summary>
    /// <param name="productId">Sản phẩm đang ghi (bỏ qua slug của chính nó).</param>
    /// <param name="texts">Bản dịch sắp ghi.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns><c>true</c> nếu trùng.</returns>
    Task<bool> AnySlugTakenAsync(Guid productId, IReadOnlyCollection<ProductText> texts, CancellationToken cancellationToken = default);

    /// <summary>Kiểm SKU đã được biến thể khác dùng (mọi sản phẩm, kể cả biến thể đã vô hiệu).</summary>
    /// <param name="variantId">Biến thể đang ghi (bỏ qua chính nó).</param>
    /// <param name="sku">SKU đã chuẩn hoá.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns><c>true</c> nếu trùng.</returns>
    Task<bool> SkuTakenAsync(Guid variantId, string sku, CancellationToken cancellationToken = default);
}

/// <summary>Chi tiết sản phẩm cho trang quản trị.</summary>
/// <param name="Id">Id.</param>
/// <param name="ProductTypeId">Nhóm.</param>
/// <param name="CategoryId">Danh mục.</param>
/// <param name="Status">Trạng thái (<c>draft</c>…).</param>
/// <param name="Version">Phiên bản để gửi lại khi sửa.</param>
/// <param name="Translations">Bản dịch.</param>
/// <param name="Attributes">Giá trị thuộc tính theo thứ tự trong nhóm.</param>
/// <param name="TaxonIds">Bộ sưu tập và thẻ đang gắn.</param>
/// <param name="Variants">Biến thể theo thứ tự tạo (kể cả đã vô hiệu).</param>
public sealed record ProductAdminDetail(Guid Id, Guid ProductTypeId, Guid CategoryId, string Status, long Version,
    ProductTranslationDto[] Translations, ProductAttributeDto[] Attributes, Guid[] TaxonIds, ProductVariantDto[] Variants);

/// <summary>Port đọc sản phẩm (phía query): Infrastructure chiếu thẳng ra DTO, không tải aggregate.</summary>
public interface IProductReadService
{
    /// <summary>Đọc chi tiết một sản phẩm.</summary>
    /// <param name="id">Sản phẩm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Chi tiết; <c>null</c> nếu không có.</returns>
    Task<ProductAdminDetail?> GetAsync(Guid id, CancellationToken cancellationToken = default);

    /// <summary>Tìm sản phẩm <c>published</c> có slug hiện hành <paramref name="slug"/> ở một locale thuộc <paramref name="locales"/>.</summary>
    /// <param name="slug">Slug.</param>
    /// <param name="locales">Chuỗi fallback; nhiều sản phẩm khớp (slug duy nhất theo locale) thì chọn locale đứng trước.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Id; <c>null</c> nếu không có hoặc chưa <c>published</c>.</returns>
    Task<Guid?> FindPublishedBySlugAsync(string slug, IReadOnlyList<string> locales, CancellationToken cancellationToken = default);

    /// <summary>Đọc SKU của một biến thể thuộc sản phẩm.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="variantId">Biến thể.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>SKU; <c>null</c> nếu không có biến thể đó trong sản phẩm.</returns>
    Task<string?> GetSkuAsync(Guid productId, Guid variantId, CancellationToken cancellationToken = default);

    /// <summary>Đọc phương thức cung cấp của biến thể đang hoạt động thuộc sản phẩm đang bán.</summary>
    /// <param name="variantId">Biến thể.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Phương thức; <c>null</c> nếu không có, đã vô hiệu hoặc sản phẩm chưa <c>published</c>.</returns>
    Task<string?> GetActiveSupplyMethodAsync(Guid variantId, CancellationToken cancellationToken = default);

    /// <summary>Đọc giá hiện hành của các biến thể đang hoạt động đã có giá, thuộc sản phẩm đang bán.</summary>
    /// <param name="variantIds">Biến thể cần đọc.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Giá theo biến thể; bỏ qua biến thể không có, đã vô hiệu, chưa đặt giá hoặc thuộc sản phẩm chưa <c>published</c>.</returns>
    Task<VariantPriceView[]> GetActivePricesAsync(IReadOnlyCollection<Guid> variantIds, CancellationToken cancellationToken = default);

    /// <summary>Đọc lịch sử đặt giá của một biến thể thuộc sản phẩm, mới nhất trước.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="variantId">Biến thể.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Lịch sử (rỗng nếu chưa đặt giá); <c>null</c> nếu không có biến thể đó trong sản phẩm.</returns>
    Task<VariantPriceHistoryRow[]?> GetPriceHistoryAsync(Guid productId, Guid variantId, CancellationToken cancellationToken = default);

    /// <summary>Đọc cấu phần chi phí ước tính của một biến thể thuộc sản phẩm (dữ liệu nội bộ).</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="variantId">Biến thể.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns><c>Found</c> = có biến thể trong sản phẩm; <c>Cost</c> = <c>null</c> nếu chưa ước tính.</returns>
    Task<(bool Found, VariantCostView? Cost)> GetCostAsync(Guid productId, Guid variantId, CancellationToken cancellationToken = default);

    /// <summary>Đọc lịch sử chuyển trạng thái của sản phẩm, cũ trước.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Lịch sử (rỗng nếu chưa chuyển lần nào); <c>null</c> nếu không có sản phẩm.</returns>
    Task<ProductStatusChangeRow[]?> GetStatusHistoryAsync(Guid productId, CancellationToken cancellationToken = default);
}

/// <summary>Một lần chuyển trạng thái của sản phẩm.</summary>
/// <param name="FromStatus">Trạng thái trước.</param>
/// <param name="ToStatus">Trạng thái sau.</param>
/// <param name="Actor">Người thực hiện (<c>sub</c>).</param>
/// <param name="Reason">Lý do.</param>
/// <param name="ChangedAt">Thời điểm (UTC).</param>
public sealed record ProductStatusChangeRow(string FromStatus, string ToStatus, string Actor, string? Reason, DateTimeOffset ChangedAt);

/// <summary>Cấu phần chi phí ước tính (VND) kèm tổng.</summary>
/// <param name="Material">Vật liệu.</param>
/// <param name="Machine">Máy.</param>
/// <param name="Labor">Nhân công.</param>
/// <param name="Parts">Linh kiện.</param>
/// <param name="PostProcessing">Hậu xử lý.</param>
/// <param name="Waste">Hao hụt.</param>
/// <param name="Packaging">Đóng gói.</param>
/// <param name="Total">Tổng ước tính.</param>
public sealed record VariantCostView(long Material, long Machine, long Labor, long Parts, long PostProcessing, long Waste, long Packaging, long Total);

/// <summary>Giá bán hiện hành của biến thể.</summary>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Price">Giá (VND).</param>
public sealed record VariantPriceView(Guid VariantId, long Price);

/// <summary>Một lần đặt giá.</summary>
/// <param name="Price">Giá (VND).</param>
/// <param name="ChangedBy">Người đặt (<c>sub</c>).</param>
/// <param name="ChangedAt">Thời điểm (UTC).</param>
public sealed record VariantPriceHistoryRow(long Price, string ChangedBy, DateTimeOffset ChangedAt);

/// <summary>Cổng tồn khả dụng theo biến thể; M1 đọc read model <c>available_stock</c> (thiếu dòng = 0), M2 nối sự kiện của <c>inventory</c>.</summary>
public interface IAvailableStock
{
    /// <summary>Đọc tồn khả dụng hiện tại của biến thể.</summary>
    /// <param name="variantId">Biến thể.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Số lượng khả dụng, &gt;= 0; chưa có dữ liệu thì 0.</returns>
    Task<int> GetAsync(Guid variantId, CancellationToken cancellationToken = default);
}
