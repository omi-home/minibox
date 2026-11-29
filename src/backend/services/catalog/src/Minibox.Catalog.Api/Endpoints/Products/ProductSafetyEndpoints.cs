using Mediator;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Products.Commands.SetProductSafety;
using Minibox.Catalog.Application.Features.Products.Queries.GetProductSafety;
using Minibox.Catalog.Application.Features.ProductTypes.Commands.SetProductTypeSafety;

namespace Minibox.Catalog.Api.Endpoints.Products;

/// <summary>Thân request đặt hồ sơ an toàn của nhóm.</summary>
/// <param name="RequiresSafetyInfo">Sản phẩm thuộc nhóm bắt buộc thông tin sử dụng/an toàn trước khi gửi duyệt.</param>
/// <param name="Warnings">Cảnh báo chung theo locale (thay hết bộ cũ), có <c>vi</c> nếu không rỗng.</param>
/// <param name="Version">Phiên bản nhóm lúc tải.</param>
public sealed record SetProductTypeSafetyRequest(bool RequiresSafetyInfo, LocalizedTextDto[] Warnings, long Version);

/// <summary>Thân request đặt thông tin sử dụng/an toàn và tuyên bố của sản phẩm.</summary>
/// <param name="Usage">Thông tin sử dụng theo locale (thay hết bộ cũ), có <c>vi</c> nếu không rỗng.</param>
/// <param name="Claims">Tuyên bố an toàn thủy sinh/vật liệu, mỗi tuyên bố gắn tệp căn cứ (upload mục đích <c>evidence</c> đã <c>ready</c>).</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record SetProductSafetyRequest(LocalizedTextDto[] Usage, SafetyClaimDto[] Claims, long Version);

/// <summary>Endpoint thông tin sử dụng và cảnh báo an toàn (Minimal API mỏng).</summary>
public static class ProductSafetyEndpoints
{
    /// <summary>Map <c>PUT /admin/product-types/{id}/safety</c> (<see cref="CatalogPermissions.AttributeManage"/>), <c>GET|PUT /admin/products/{id}/safety</c>
    /// (<see cref="CatalogPermissions.ProductManage"/>) và công khai <c>GET /products/{id}/safety?locale=</c> (sản phẩm đã xuất bản).</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapProductSafetyEndpoints(this IEndpointRouteBuilder endpoints)
    {
        endpoints.MapGroup("/admin/product-types").WithTags("ProductTypes").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.AttributeManage))
            .MapPut("{id:guid}/safety", async (Guid id, SetProductTypeSafetyRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SetProductTypeSafety(id, body.RequiresSafetyInfo, body.Warnings, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        var admin = endpoints.MapGroup("/admin/products").WithTags("Products").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.ProductManage));
        admin.MapGet("{id:guid}/safety", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetProductSafety(id), ct)).ToHttpResult())
            .Produces<ProductSafetyAdminView>();
        admin.MapPut("{id:guid}/safety", async (Guid id, SetProductSafetyRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SetProductSafety(id, body.Usage, body.Claims, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        endpoints.MapGet("/products/{id:guid}/safety", async (Guid id, string? locale, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetPublicProductSafety(id, locale ?? "vi"), ct)).ToHttpResult())
            .WithTags("Products").Produces<ProductSafetyView>();
        return endpoints;
    }
}
