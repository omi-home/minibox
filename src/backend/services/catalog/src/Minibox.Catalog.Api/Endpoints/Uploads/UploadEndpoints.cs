using Mediator;
using Microsoft.AspNetCore.Mvc;
using Minibox.BuildingBlocks.Application.Behaviors;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Uploads.Commands.CompleteUpload;
using Minibox.Catalog.Application.Features.Uploads.Commands.RequestUpload;
using Minibox.Catalog.Application.Features.Uploads.Queries.GetUpload;

namespace Minibox.Catalog.Api.Endpoints.Uploads;

/// <summary>Thân request xin presigned PUT.</summary>
/// <param name="FileName">Tên file gốc.</param>
/// <param name="ContentType">Loại file: file in <c>model/stl</c>, <c>model/3mf</c>, <c>model/step</c>; tệp căn cứ xem <paramref name="Purpose"/>.</param>
/// <param name="Size">Dung lượng (byte), tối đa 100 MiB.</param>
/// <param name="Purpose">Mục đích: <c>print_file</c> (mặc định; STL/3MF/STEP, bucket <c>catalog-files</c>) hoặc <c>evidence</c>
/// (tệp căn cứ <c>image/png</c>, <c>image/jpeg</c>, <c>application/pdf</c>, bucket <c>catalog-evidence</c>).</param>
public sealed record RequestUploadRequest(string FileName, string ContentType, long Size, string? Purpose = null);

/// <summary>Endpoint upload file in (Minimal API mỏng): xin presigned PUT → client PUT vào <c>quarantine/</c> → báo xong → kiểm nền → xem trạng thái.</summary>
public static class UploadEndpoints
{
    const string UploadPurposeDefault = "print_file";

    /// <summary>Map <c>POST /admin/uploads</c>, <c>POST /admin/uploads/{id}/complete</c>, <c>GET /admin/uploads/{id}</c>
    /// (quyền <see cref="CatalogPermissions.FileManage"/>).</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapUploadEndpoints(this IEndpointRouteBuilder endpoints)
    {
        var admin = endpoints.MapGroup("/admin/uploads").WithTags("Uploads")
            .WithMetadata(new RequirePermissionAttribute(CatalogPermissions.FileManage));
        admin.MapPost("", async (RequestUploadRequest body, [FromHeader(Name = IdempotencyKey.HeaderName)] string idempotencyKey,
                ISender sender, CancellationToken ct) =>
                (await sender.Send(new RequestUpload(body.FileName, body.ContentType, body.Size, body.Purpose ?? UploadPurposeDefault, idempotencyKey), ct)).ToHttpResult())
            .Produces<UploadTicket>();
        admin.MapPost("{id:guid}/complete", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new CompleteUpload(id), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        admin.MapGet("{id:guid}", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetUpload(id), ct)).ToHttpResult())
            .Produces<FileUploadView>();
        return endpoints;
    }
}
