using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Application.Storage;
using Minibox.BuildingBlocks.Domain;
using Minibox.Content.Application.Abstractions;
using Minibox.Content.Domain.Aggregates.Media;

namespace Minibox.Content.Application.Features.Media.Commands.RequestMediaUpload;

/// <summary>Vé tải ảnh: client <c>PUT</c> nội dung tới <paramref name="Url"/> với header <c>Content-Type</c> bằng <paramref name="ContentType"/>
/// trước <paramref name="ExpiresAt"/>, rồi gọi báo xong.</summary>
/// <param name="Id">Id ảnh.</param>
/// <param name="Url">Presigned PUT vào <c>quarantine/</c> của bucket <c>content-media</c>.</param>
/// <param name="ContentType">Content-Type bắt buộc khi PUT (nằm trong chữ ký).</param>
/// <param name="ExpiresAt">Hết hạn URL.</param>
public sealed record MediaUploadTicket(Guid Id, Uri Url, string ContentType, DateTimeOffset ExpiresAt);

/// <summary>Lệnh xin presigned PUT cho ảnh công khai; cần quyền <see cref="ContentPermissions.MediaManage"/>, gửi lặp cùng <c>Idempotency-Key</c> trả lại vé lần đầu.</summary>
/// <param name="FileName">Tên file gốc.</param>
/// <param name="ContentType"><c>image/png</c>, <c>image/jpeg</c> hoặc <c>image/webp</c>.</param>
/// <param name="Size">Dung lượng (byte); khác dung lượng thật thì bị từ chối khi kiểm.</param>
/// <param name="IdempotencyKey">Khoá do client sinh (header <c>Idempotency-Key</c>).</param>
public sealed record RequestMediaUpload(string FileName, string ContentType, long Size, string IdempotencyKey)
    : ICommand<MediaUploadTicket>, IIdempotentCommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => ContentPermissions.MediaManage;
}

/// <summary>Kiểm dữ liệu vào trước khi mở transaction.</summary>
public sealed class RequestMediaUploadValidator : AbstractValidator<RequestMediaUpload>
{
    /// <summary>Khai báo luật: có tên file và Content-Type (giới hạn độ dài); phần nghiệp vụ kiểm ở <see cref="MediaImage.Create"/>.</summary>
    public RequestMediaUploadValidator()
    {
        RuleFor(x => x.FileName).NotEmpty().MaximumLength(MediaImage.FileNameMaxLength);
        RuleFor(x => x.ContentType).NotEmpty().MaximumLength(100);
    }
}

/// <summary>Tạo <see cref="MediaImage"/> chờ tải và ký presigned PUT vào <c>quarantine/</c>.</summary>
/// <param name="images">Repository ảnh.</param>
/// <param name="storage">Kho object.</param>
/// <param name="currentUser">Người gọi.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class RequestMediaUploadHandler(IMediaImageRepository images, IObjectStorage storage, ICurrentUser currentUser, TimeProvider time)
    : ICommandHandler<RequestMediaUpload, MediaUploadTicket>
{
    /// <summary>Thời hạn presigned PUT.</summary>
    public static readonly TimeSpan UrlLifetime = TimeSpan.FromMinutes(15);

    /// <inheritdoc/>
    /// <returns>Vé tải lên; lỗi của <see cref="MediaImage.Create"/>.</returns>
    public async ValueTask<Result<MediaUploadTicket>> Handle(RequestMediaUpload command, CancellationToken cancellationToken)
    {
        var now = time.GetUtcNow();
        var created = MediaImage.Create(command.FileName, FileSignatures.KindOf(command.ContentType), command.Size, currentUser.UserId ?? "system", now);
        if (created.IsFailure)
            return created.Error;
        var image = created.Value;
        await images.AddAsync(image, cancellationToken);
        var contentType = FileSignatures.ContentTypes[image.Kind];
        var expiresAt = now + UrlLifetime;
        var url = await storage.PresignPutAsync(ContentMedia.Bucket, image.QuarantineKey, contentType, expiresAt, cancellationToken);
        return new MediaUploadTicket(image.Id, url, contentType, expiresAt);
    }
}
