using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Uploads;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Uploads.Commands.CompleteUpload;

/// <summary>Lệnh báo đã PUT xong; cần quyền <see cref="CatalogPermissions.FileManage"/>. Gọi lặp an toàn.</summary>
/// <param name="UploadId">Upload.</param>
public sealed record CompleteUpload(Guid UploadId) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.FileManage;
}

/// <summary>Chuyển upload sang kiểm; sự kiện <see cref="FileUploadCompleted"/> vào outbox thành lệnh kiểm chạy nền.</summary>
/// <param name="uploads">Repository upload.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class CompleteUploadHandler(IFileUploadRepository uploads, TimeProvider time) : ICommandHandler<CompleteUpload>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="UploadErrors.NotFound"/>, <see cref="UploadErrors.AlreadyInspected"/>.</returns>
    public async ValueTask<Result> Handle(CompleteUpload command, CancellationToken cancellationToken)
    {
        if (await uploads.GetForUpdateAsync(command.UploadId, cancellationToken) is not { } upload)
            return UploadErrors.NotFound;
        var completed = upload.Complete(time.GetUtcNow());
        if (completed.IsFailure || upload.DomainEvents.Count == 0)
            return completed;
        return await uploads.UpdateAsync(upload, upload.Version, cancellationToken);
    }
}
