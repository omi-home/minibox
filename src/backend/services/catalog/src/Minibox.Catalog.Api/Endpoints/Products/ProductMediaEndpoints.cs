using Mediator;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Products.Commands.SetProductMedia;
using Minibox.Catalog.Application.Features.Products.Commands.SetProductPreviews;
using Minibox.Catalog.Application.Features.Products.Queries.GetProductMedia;

namespace Minibox.Catalog.Api.Endpoints.Products;

/// <summary>Thân request đặt ảnh công khai của sản phẩm.</summary>
/// <param name="Media">Ảnh theo thứ tự hiển thị (thay hết bộ cũ).</param>
/// <param name="Version">Phiên bản media lúc tải (0 khi chưa có).</param>
public sealed record SetProductMediaRequest(ProductMediaDto[] Media, long Version);

/// <summary>Thân request đặt asset xem trước 3D của sản phẩm.</summary>
/// <param name="Previews">Asset (chỉ mã băm; key do hệ thống suy ra) theo thứ tự, thay hết bộ cũ.</param>
/// <param name="Version">Phiên bản media lúc tải (0 khi chưa có).</param>
public sealed record SetProductPreviewsRequest(ProductPreviewDto[] Previews, long Version);

/// <summary>Endpoint media sản phẩm (Minimal API mỏng); quyền <see cref="CatalogPermissions.ProductManage"/>.</summary>
public static class ProductMediaEndpoints
{
    /// <summary>Map <c>GET /admin/products/{id}/media</c>, <c>PUT /admin/products/{id}/media</c> và <c>PUT /admin/products/{id}/previews</c>.</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapProductMediaEndpoints(this IEndpointRouteBuilder endpoints)
    {
        var admin = endpoints.MapGroup("/admin/products").WithTags("Products").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.ProductManage));
        admin.MapGet("{id:guid}/media", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetProductMedia(id), ct)).ToHttpResult())
            .Produces<ProductMediaView>();
        admin.MapPut("{id:guid}/media", async (Guid id, SetProductMediaRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SetProductMedia(id, body.Media, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        admin.MapPut("{id:guid}/previews", async (Guid id, SetProductPreviewsRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SetProductPreviews(id, body.Previews, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        return endpoints;
    }
}
