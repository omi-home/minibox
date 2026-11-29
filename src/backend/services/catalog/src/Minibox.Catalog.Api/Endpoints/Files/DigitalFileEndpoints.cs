using Mediator;
using Microsoft.AspNetCore.Mvc;
using Minibox.BuildingBlocks.Application.Behaviors;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Files.Commands.AddFileVersion;
using Minibox.Catalog.Application.Features.Files.Commands.CreateDigitalFile;
using Minibox.Catalog.Application.Features.Files.Commands.SetFileRights;
using Minibox.Catalog.Application.Features.Files.Queries.ListProductFiles;

namespace Minibox.Catalog.Api.Endpoints.Files;

/// <summary>Thân request tạo file số.</summary>
/// <param name="Name">Tên hiển thị.</param>
/// <param name="UploadId">Upload file in đã <c>ready</c> làm phiên bản 1.</param>
/// <param name="VariantId">Biến thể của sản phẩm; bỏ trống = cả sản phẩm.</param>
public sealed record CreateDigitalFileRequest(string Name, Guid UploadId, Guid? VariantId = null);

/// <summary>Thân request thêm phiên bản file.</summary>
/// <param name="UploadId">Upload file in đã <c>ready</c>.</param>
/// <param name="Version">Phiên bản bản ghi file lúc tải.</param>
public sealed record AddFileVersionRequest(Guid UploadId, long Version);

/// <summary>Thân request đặt hồ sơ nguồn và giấy phép bán kèm file.</summary>
/// <param name="Source">Hồ sơ nguồn và ba quyền.</param>
/// <param name="Version">Phiên bản bản ghi file lúc tải.</param>
/// <param name="License">Giấy phép bán kèm file; bỏ trống = không bán file.</param>
public sealed record SetFileRightsRequest(FileSourceDto Source, long Version, SaleLicenseDto? License = null);

/// <summary>Endpoint file số (Minimal API mỏng); quyền <see cref="CatalogPermissions.FileManage"/>.</summary>
public static class DigitalFileEndpoints
{
    /// <summary>Map <c>GET|POST /admin/products/{id}/files</c> và <c>POST /admin/files/{id}/versions</c>, <c>PUT /admin/files/{id}/rights</c>.</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapDigitalFileEndpoints(this IEndpointRouteBuilder endpoints)
    {
        var admin = endpoints.MapGroup("/admin").WithTags("Files").WithMetadata(new RequirePermissionAttribute(CatalogPermissions.FileManage));
        admin.MapGet("products/{id:guid}/files", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new ListProductFiles(id), ct)).ToHttpResult())
            .Produces<DigitalFileView[]>();
        admin.MapPost("products/{id:guid}/files", async (Guid id, CreateDigitalFileRequest body, [FromHeader(Name = IdempotencyKey.HeaderName)] string idempotencyKey,
                ISender sender, CancellationToken ct) =>
                (await sender.Send(new CreateDigitalFile(id, body.VariantId, body.Name, body.UploadId, idempotencyKey), ct)).ToHttpResult())
            .Produces<Guid>();
        admin.MapPost("files/{id:guid}/versions", async (Guid id, AddFileVersionRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new AddFileVersion(id, body.UploadId, body.Version), ct)).ToHttpResult())
            .Produces<int>();
        admin.MapPut("files/{id:guid}/rights", async (Guid id, SetFileRightsRequest body, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SetFileRights(id, body.Source, body.License, body.Version), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        return endpoints;
    }
}
