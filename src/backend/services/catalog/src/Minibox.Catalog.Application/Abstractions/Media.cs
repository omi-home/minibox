using Minibox.BuildingBlocks.Application;
using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Repository của <see cref="ProductGallery"/> (Id = id sản phẩm).</summary>
public interface IProductGalleryRepository : IRepository<ProductGallery, Guid>;

/// <summary>Ảnh công khai của sản phẩm/biến thể (request và view).</summary>
/// <param name="MediaId">Id media ở service content.</param>
/// <param name="VariantId">Biến thể; <c>null</c> = ảnh chung.</param>
/// <param name="Alt">Alt theo locale, có <c>vi</c>.</param>
public sealed record ProductMediaDto(Guid MediaId, Guid? VariantId, LocalizedTextDto[] Alt);

/// <summary>Asset xem trước 3D (request).</summary>
/// <param name="Sha256">SHA-256 hex thường của asset đã tối ưu.</param>
/// <param name="VariantId">Biến thể; <c>null</c> = cả sản phẩm.</param>
public sealed record ProductPreviewDto(string Sha256, Guid? VariantId);

/// <summary>Asset xem trước cho trang quản trị.</summary>
/// <param name="Bucket">Luôn <c>catalog-preview</c>.</param>
/// <param name="Key">Key <c>preview/{sha256}.glb</c> (không bao giờ là file in).</param>
/// <param name="Sha256">SHA-256 hex thường.</param>
/// <param name="VariantId">Biến thể; <c>null</c> = cả sản phẩm.</param>
public sealed record ProductPreviewView(string Bucket, string Key, string Sha256, Guid? VariantId);

/// <summary>Media của sản phẩm cho trang quản trị.</summary>
/// <param name="Version">Phiên bản bản ghi để gửi lại khi sửa; 0 nếu chưa có media.</param>
/// <param name="Media">Ảnh công khai theo thứ tự.</param>
/// <param name="Previews">Asset xem trước theo thứ tự.</param>
public sealed record ProductMediaView(long Version, ProductMediaDto[] Media, ProductPreviewView[] Previews);

/// <summary>Port đọc media sản phẩm (phía query).</summary>
public interface IProductMediaReadService
{
    /// <summary>Đọc media của sản phẩm.</summary>
    /// <param name="productId">Sản phẩm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Media (rỗng, version 0 nếu chưa có), hoặc <c>null</c> nếu không có sản phẩm.</returns>
    Task<ProductMediaView?> GetAsync(Guid productId, CancellationToken cancellationToken = default);
}
