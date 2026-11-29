using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Content.Application.Abstractions;
using Minibox.Content.Domain.Aggregates.Media;
using Minibox.Content.Domain.Errors;

namespace Minibox.Content.Application.Features.Media.Commands.CompleteMediaUpload;

/// <summary>Lệnh báo client đã PUT xong ảnh; cần quyền <see cref="ContentPermissions.MediaManage"/>. Gọi lại khi đang xử lý vẫn thành công.</summary>
/// <param name="MediaId">Ảnh.</param>
public sealed record CompleteMediaUpload(Guid MediaId) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => ContentPermissions.MediaManage;
}

/// <summary>Chuyển ảnh sang xử lý; sự kiện <see cref="MediaUploadCompleted"/> vào outbox thành lệnh kiểm + xử lý chạy nền.</summary>
/// <param name="images">Repository ảnh.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class CompleteMediaUploadHandler(IMediaImageRepository images, TimeProvider time) : ICommandHandler<CompleteMediaUpload>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="MediaErrors.NotFound"/>, <see cref="MediaErrors.AlreadyProcessed"/>.</returns>
    public async ValueTask<Result> Handle(CompleteMediaUpload command, CancellationToken cancellationToken)
    {
        if (await images.GetForUpdateAsync(command.MediaId, cancellationToken) is not { } image)
            return MediaErrors.NotFound;
        var completed = image.Complete(time.GetUtcNow());
        if (completed.IsFailure || image.DomainEvents.Count == 0)
            return completed;
        return await images.UpdateAsync(image, image.Version, cancellationToken);
    }
}
