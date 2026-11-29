using Mediator;
using Microsoft.AspNetCore.Mvc;
using Minibox.BuildingBlocks.Application.Behaviors;
using Minibox.BuildingBlocks.Web;
using Minibox.Content.Application.Abstractions;
using Minibox.Content.Application.Features.Media.Commands.CompleteMediaUpload;
using Minibox.Content.Application.Features.Media.Commands.RequestMediaUpload;
using Minibox.Content.Application.Features.Media.Queries.GetMediaImage;

namespace Minibox.Content.Api.Endpoints.Media;

/// <summary>Thân request xin presigned PUT cho ảnh.</summary>
/// <param name="FileName">Tên file gốc.</param>
/// <param name="ContentType"><c>image/png</c>, <c>image/jpeg</c> hoặc <c>image/webp</c>.</param>
/// <param name="Size">Dung lượng (byte), tối đa 20 MiB.</param>
public sealed record RequestMediaUploadRequest(string FileName, string ContentType, long Size);

/// <summary>Endpoint media công khai (Minimal API mỏng): xin presigned PUT → client PUT vào <c>quarantine/</c> → báo xong → kiểm + xử lý nền → xem
/// các bản công khai.</summary>
public static class MediaEndpoints
{
    /// <summary>Map <c>POST /admin/media</c>, <c>POST /admin/media/{id}/complete</c>, <c>GET /admin/media/{id}</c> (quyền <see cref="ContentPermissions.MediaManage"/>).</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapMediaEndpoints(this IEndpointRouteBuilder endpoints)
    {
        var admin = endpoints.MapGroup("/admin/media").WithTags("Media").WithMetadata(new RequirePermissionAttribute(ContentPermissions.MediaManage));
        admin.MapPost("", async (RequestMediaUploadRequest body, [FromHeader(Name = IdempotencyKey.HeaderName)] string idempotencyKey,
                ISender sender, CancellationToken ct) =>
                (await sender.Send(new RequestMediaUpload(body.FileName, body.ContentType, body.Size, idempotencyKey), ct)).ToHttpResult())
            .Produces<MediaUploadTicket>();
        admin.MapPost("{id:guid}/complete", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new CompleteMediaUpload(id), ct)).ToHttpResult())
            .Produces(StatusCodes.Status204NoContent);
        admin.MapGet("{id:guid}", async (Guid id, ISender sender, CancellationToken ct) =>
                (await sender.Send(new GetMediaImage(id), ct)).ToHttpResult())
            .Produces<MediaImageView>();
        return endpoints;
    }
}
