using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Application.Storage;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Uploads;

namespace Minibox.Catalog.Application.Features.Uploads.Commands.RequestUpload;

/// <summary>Vé tải lên: client <c>PUT</c> nội dung tới <paramref name="Url"/> với header <c>Content-Type</c> bằng <paramref name="ContentType"/>
/// trước <paramref name="ExpiresAt"/>, rồi gọi báo xong.</summary>
/// <param name="Id">Id upload.</param>
/// <param name="Url">Presigned PUT vào <c>quarantine/</c>.</param>
/// <param name="ContentType">Content-Type bắt buộc khi PUT (nằm trong chữ ký).</param>
/// <param name="ExpiresAt">Hết hạn URL.</param>
public sealed record UploadTicket(Guid Id, Uri Url, string ContentType, DateTimeOffset ExpiresAt);

/// <summary>Lệnh xin presigned PUT cho file in; cần quyền <see cref="CatalogPermissions.FileManage"/>, gửi lặp cùng <c>Idempotency-Key</c> trả lại vé lần đầu.</summary>
/// <param name="FileName">Tên file gốc.</param>
/// <param name="ContentType">Loại file (<c>model/stl</c>, <c>model/3mf</c>, <c>model/step</c>).</param>
/// <param name="Size">Dung lượng (byte); khác dung lượng thật thì bị từ chối khi kiểm.</param>
/// <param name="Purpose">Mục đích (<see cref="UploadPurposes"/>): file in hoặc tệp căn cứ (<c>image/png</c>, <c>image/jpeg</c>, <c>application/pdf</c>).</param>
/// <param name="IdempotencyKey">Khoá do client sinh (header <c>Idempotency-Key</c>).</param>
public sealed record RequestUpload(string FileName, string ContentType, long Size, string Purpose, string IdempotencyKey)
    : ICommand<UploadTicket>, IIdempotentCommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.FileManage;
}

/// <summary>Kiểm dữ liệu vào trước khi mở transaction.</summary>
public sealed class RequestUploadValidator : AbstractValidator<RequestUpload>
{
    /// <summary>Khai báo luật: có tên file và Content-Type (giới hạn độ dài); phần nghiệp vụ kiểm ở <see cref="FileUpload.Create"/>.</summary>
    public RequestUploadValidator()
    {
        RuleFor(x => x.FileName).NotEmpty().MaximumLength(FileUpload.FileNameMaxLength);
        RuleFor(x => x.ContentType).NotEmpty().MaximumLength(100);
    }
}

/// <summary>Tạo <see cref="FileUpload"/> chờ tải và ký presigned PUT vào <c>quarantine/</c> của bucket theo mục đích (<see cref="CatalogBuckets.Of"/>).</summary>
/// <param name="uploads">Repository upload.</param>
/// <param name="storage">Kho object.</param>
/// <param name="currentUser">Người gọi.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class RequestUploadHandler(IFileUploadRepository uploads, IObjectStorage storage, ICurrentUser currentUser, TimeProvider time)
    : ICommandHandler<RequestUpload, UploadTicket>
{
    /// <summary>Thời hạn presigned PUT.</summary>
    public static readonly TimeSpan UrlLifetime = TimeSpan.FromMinutes(15);

    /// <inheritdoc/>
    /// <returns>Vé tải lên; lỗi của <see cref="FileUpload.Create"/>.</returns>
    public async ValueTask<Result<UploadTicket>> Handle(RequestUpload command, CancellationToken cancellationToken)
    {
        var now = time.GetUtcNow();
        var created = FileUpload.Create(command.Purpose, command.FileName, command.ContentType, FileSignatures.KindOf(command.ContentType), command.Size,
            currentUser.UserId ?? "system", now);
        if (created.IsFailure)
            return created.Error;
        var upload = created.Value;
        await uploads.AddAsync(upload, cancellationToken);
        var contentType = FileSignatures.ContentTypes[upload.Kind];
        var expiresAt = now + UrlLifetime;
        var url = await storage.PresignPutAsync(CatalogBuckets.Of(upload.Purpose), upload.QuarantineKey, contentType, expiresAt, cancellationToken);
        return new UploadTicket(upload.Id, url, contentType, expiresAt);
    }
}
