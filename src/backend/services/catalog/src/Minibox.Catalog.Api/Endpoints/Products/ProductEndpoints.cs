using Mediator;
using Microsoft.AspNetCore.Mvc;
using Minibox.BuildingBlocks.Application.Behaviors;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Products;
using Minibox.Catalog.Application.Features.Products.Commands.AddVariant;
using Minibox.Catalog.Application.Features.Products.Commands.CreateProduct;
using Minibox.Catalog.Application.Features.Products.Commands.ProductRevisions;
using Minibox.Catalog.Application.Features.Products.Commands.ReviewProduct;
using Minibox.Catalog.Application.Features.Products.Commands.ReviewProducts;
using Minibox.Catalog.Application.Features.Products.Commands.SubmitProduct;
using Minibox.Catalog.Application.Features.Products.Commands.SetVariantActive;
using Minibox.Catalog.Application.Features.Products.Commands.SetVariantCost;
using Minibox.Catalog.Application.Features.Products.Commands.SetVariantPrice;
using Minibox.Catalog.Application.Features.Products.Commands.UpdateVariant;
using Minibox.Catalog.Application.Features.Products.Commands.UpdateProduct;
using Minibox.Catalog.Application.Features.Products.Queries.GetProduct;
using Minibox.Catalog.Application.Features.Products.Queries.GetProductRevision;
using Minibox.Catalog.Application.Features.Products.Queries.GetProductStatusHistory;
using Minibox.Catalog.Application.Features.Products.Queries.GetVariantBarcode;
using Minibox.Catalog.Application.Features.Products.Queries.GetVariantCost;
using Minibox.Catalog.Application.Features.Products.Queries.GetVariantPriceHistory;
using Minibox.Catalog.Application.Features.Products.Queries.GetVariantPrices;
using Minibox.Catalog.Application.Features.Products.Queries.GetVariantSupply;
using Minibox.Catalog.Application.Features.Products.Queries.GetPublicProduct;

namespace Minibox.Catalog.Api.Endpoints.Products;

/// <summary>Thân request tạo sản phẩm nháp.</summary>
/// <param name="ProductTypeId">Nhóm.</param>
/// <param name="CategoryId">Danh mục.</param>
/// <param name="Translations">Bản dịch, bắt buộc có <c>vi</c>.</param>
/// <param name="Attributes">Giá trị thuộc tính mô tả.</param>
public sealed record CreateProductRequest(Guid ProductTypeId, Guid CategoryId, ProductTranslationDto[] Translations, ProductAttributeDto[] Attributes);

/// <summary>Thân request sửa sản phẩm nháp.</summary>
/// <param name="ProductTypeId">Nhóm.</param>
/// <param name="CategoryId">Danh mục.</param>
/// <param name="Translations">Bộ bản dịch mới (thay hết bộ cũ).</param>
/// <param name="Attributes">Bộ giá trị thuộc tính mới (thay hết bộ cũ).</param>
/// <param name="Version">Phiên bản lúc tải.</param>
public sealed record UpdateProductRequest(Guid ProductTypeId, Guid CategoryId, ProductTranslationDto[] Translations, ProductAttributeDto[] Attributes, long Version);

/// <summary>Thân request tạo biến thể.</summary>
/// <param name="Sku">SKU, duy nhất toàn hệ thống.</param>
/// <param name="Options">Tổ hợp được chọn.</param>
/// <param name="Data">Dữ liệu riêng.</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record AddVariantRequest(string Sku, VariantOptionDto[] Options, VariantDataDto Data, long Version);

/// <summary>Thân request sửa dữ liệu riêng của biến thể.</summary>
/// <param name="Data">Dữ liệu mới (thay trọn).</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record UpdateVariantRequest(VariantDataDto Data, long Version);

/// <summary>Thân request vô hiệu/kích hoạt biến thể.</summary>
/// <param name="Active"><c>true</c> = kích hoạt, <c>false</c> = vô hiệu.</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record SetVariantActiveRequest(bool Active, long Version);

/// <summary>Thân request đặt giá bán biến thể.</summary>
/// <param name="Price">Giá mới (VND).</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record SetVariantPriceRequest(long Price, long Version);

/// <summary>Thân request thay cấu phần chi phí ước tính (VND, mỗi cấu phần &gt;= 0).</summary>
/// <param name="Material">Vật liệu.</param>
/// <param name="Machine">Máy.</param>
/// <param name="Labor">Nhân công.</param>
/// <param name="Parts">Linh kiện.</param>
/// <param name="PostProcessing">Hậu xử lý.</param>
/// <param name="Waste">Hao hụt.</param>
/// <param name="Packaging">Đóng gói.</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record SetVariantCostRequest(long Material, long Machine, long Labor, long Parts, long PostProcessing, long Waste, long Packaging, long Version);

/// <summary>Thân request gửi duyệt.</summary>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record SubmitProductRequest(long Version);

/// <summary>Thân request duyệt hàng loạt: một hành động cho nhiều sản phẩm.</summary>
/// <param name="Action"><c>approve</c>, <c>reject</c>, <c>pause</c>, <c>resume</c> hoặc <c>archive</c>.</param>
/// <param name="Reason">Lý do dùng chung (bắt buộc khi <c>reject</c>/<c>pause</c>).</param>
/// <param name="Items">Sản phẩm và phiên bản lúc tải, tối đa 100.</param>
public sealed record ReviewProductsRequest(string Action, string? Reason, ReviewItem[] Items);

/// <summary>Thân request của người duyệt.</summary>
/// <param name="Action"><c>approve</c>, <c>reject</c>, <c>pause</c>, <c>resume</c> hoặc <c>archive</c>.</param>
/// <param name="Reason">Lý do (bắt buộc khi <c>reject</c>/<c>pause</c>).</param>
/// <param name="Version">Phiên bản sản phẩm lúc tải.</param>
public sealed record ReviewProductRequest(string Action, string? Reason, long Version);

/// <summary>Endpoint sản phẩm (Minimal API mỏng): request → command/query qua <see cref="ISender"/> → <c>Result</c> → HTTP/ProblemDetails.</summary>
public static class ProductEndpoints
{
    /// <summary>Map <c>POST /admin/products</c>, <c>GET|PUT /admin/products/{id}</c>, <c>POST /admin/products/{id}/variants</c>,
    /// <c>PUT /admin/products/{id}/variants/{variantId}</c>, <c>…/active</c> và <c>GET …/barcode?kind=code128|qr</c> (SVG) (quyền <see cref="CatalogPermissions.ProductManage"/>);
    /// <c>GET /admin/products/{id}/status-history</c>; <c>POST …/review-batch</c> (duyệt hàng loạt, trả kết quả từng sản phẩm); bản sửa của sản phẩm đang bán: <c>GET …/revision</c> (khác biệt với bản đang bán), <c>POST …/revision/submit</c>, <c>POST …/revision/review</c>; <c>POST …/submit</c> (quyền <see cref="CatalogPermissions.ProductSubmit"/>), <c>POST …/review</c>
    /// (duyệt/từ chối/tạm dừng/mở lại/lưu trữ, quyền <see cref="CatalogPermissions.ProductApprove"/>);
    /// <c>PUT|GET /admin/products/{id}/variants/{variantId}/price(s)</c> (đặt giá, lịch sử), <c>PUT|GET …/cost</c> (chi phí ước tính nội bộ; quyền <see cref="CatalogPermissions.PriceWrite"/>);
    /// công khai <c>GET /products/{slug}?locale=</c> (chi tiết sản phẩm <c>published</c>, DTO không dữ liệu nội bộ), <c>GET /variants/{variantId}/supply?quantity=n</c> (nhãn có sẵn/cần in, tách số lượng) và <c>GET /variants/prices?ids=…</c> (giá hiện hành).</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapProductEndpoints(this IEndpointRouteBuilder endpoints)
    {
        var admin = endpoints.MapGroup("/admin/products").WithTags("Products")
            .WithMetadata(new RequirePermissionAttribute(CatalogPermissions.ProductManage));
        admin.MapPost("", async (CreateProductRequest body, [FromHeader(Name = IdempotencyKey.HeaderName)] string idempotencyKey,
                ISender sender, CancellationToken ct) =>
                (await sender.Send(new CreateProduct(body.ProductTypeId, body.CategoryId, body.Translations, body.Attributes, idempotencyKey), ct)).ToHttpResult())
            .Produces<Guid>();
        admin.MapGet("{id:guid}", async (Guid id, ISender sender, CancellationToken ct) => (await sender.Send(new GetProduct(id), ct)).ToHttpResult())
            .Produces<ProductAdminDetail>();
        admin.MapPut("{id:guid}", async (Guid id, UpdateProductRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new UpdateProduct(id, body.ProductTypeId, body.CategoryId, body.Translations, body.Attributes, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        admin.MapPost("{id:guid}/variants", async (Guid id, AddVariantRequest body, [FromHeader(Name = IdempotencyKey.HeaderName)] string idempotencyKey,
                ISender sender, CancellationToken ct) =>
                (await sender.Send(new AddVariant(id, body.Sku, body.Options, body.Data, body.Version, idempotencyKey), ct)).ToHttpResult())
            .Produces<Guid>();
        admin.MapPut("{id:guid}/variants/{variantId:guid}", async (Guid id, Guid variantId, UpdateVariantRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new UpdateVariant(id, variantId, body.Data, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        admin.MapPut("{id:guid}/variants/{variantId:guid}/active", async (Guid id, Guid variantId, SetVariantActiveRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SetVariantActive(id, variantId, body.Active, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        admin.MapGet("{id:guid}/variants/{variantId:guid}/barcode", async (Guid id, Guid variantId, string kind, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetVariantBarcode(id, variantId, kind), ct)).ToHttpResult(svg => Results.Content(svg, "image/svg+xml")))
            .Produces<string>(StatusCodes.Status200OK, "image/svg+xml");
        admin.MapGet("{id:guid}/status-history", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetProductStatusHistory(id), ct)).ToHttpResult())
            .Produces<ProductStatusChangeRow[]>();
        endpoints.MapGroup("/admin/products").WithTags("Products").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.ProductSubmit))
            .MapPost("{id:guid}/submit", async (Guid id, SubmitProductRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SubmitProduct(id, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        endpoints.MapGroup("/admin/products").WithTags("Products").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.ProductApprove))
            .MapPost("{id:guid}/review", async (Guid id, ReviewProductRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new ReviewProduct(id, body.Action, body.Reason, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        admin.MapGet("{id:guid}/revision", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetProductRevision(id), ct)).ToHttpResult())
            .Produces<ProductRevisionDiff>();
        endpoints.MapGroup("/admin/products").WithTags("Products").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.ProductSubmit))
            .MapPost("{id:guid}/revision/submit", async (Guid id, SubmitProductRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SubmitProductRevision(id, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        endpoints.MapGroup("/admin/products").WithTags("Products").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.ProductApprove))
            .MapPost("{id:guid}/revision/review", async (Guid id, ReviewProductRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new ReviewProductRevision(id, body.Action, body.Reason, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        endpoints.MapGroup("/admin/products").WithTags("Products").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.ProductApprove))
            .MapPost("review-batch", async (ReviewProductsRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new ReviewProducts(body.Action, body.Reason, body.Items), ct)).ToHttpResult())
            .Produces<ReviewItemResult[]>();
        var pricing = endpoints.MapGroup("/admin/products").WithTags("Products")
            .WithMetadata(new RequirePermissionAttribute(CatalogPermissions.PriceWrite));
        pricing.MapPut("{id:guid}/variants/{variantId:guid}/price", async (Guid id, Guid variantId, SetVariantPriceRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SetVariantPrice(id, variantId, body.Price, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        pricing.MapGet("{id:guid}/variants/{variantId:guid}/prices", async (Guid id, Guid variantId, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetVariantPriceHistory(id, variantId), ct)).ToHttpResult())
            .Produces<VariantPriceHistoryRow[]>();
        pricing.MapPut("{id:guid}/variants/{variantId:guid}/cost", async (Guid id, Guid variantId, SetVariantCostRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SetVariantCost(id, variantId, body.Material, body.Machine, body.Labor, body.Parts, body.PostProcessing, body.Waste,
                    body.Packaging, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        pricing.MapGet("{id:guid}/variants/{variantId:guid}/cost", async (Guid id, Guid variantId, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetVariantCost(id, variantId), ct)).ToHttpResult())
            .Produces<VariantCostView>();
        endpoints.MapGet("/variants/prices", async ([FromQuery] Guid[]? ids, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetVariantPrices(ids ?? []), ct)).ToHttpResult())
            .WithTags("Products").Produces<VariantPriceView[]>();
        endpoints.MapGet("/variants/{variantId:guid}/supply", async (Guid variantId, int? quantity, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetVariantSupply(variantId, quantity ?? 1), ct)).ToHttpResult())
            .WithTags("Products").Produces<VariantSupplyView>();
        endpoints.MapGet("/products/{slug}", async (string slug, string? locale, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetPublicProduct(slug, locale ?? "vi"), ct)).ToHttpResult())
            .WithTags("Products").Produces<PublicProductView>();
        return endpoints;
    }
}
