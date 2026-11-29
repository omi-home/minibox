using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Application.Storage;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Uploads;

namespace Minibox.Catalog.Application.Features.Uploads.Commands.InspectFileUpload;

/// <summary>Lệnh nội bộ kiểm upload trong quarantine; chỉ chạy từ queue <see cref="InspectUpload"/> (không có endpoint).</summary>
/// <param name="UploadId">Upload.</param>
public sealed record InspectFileUpload(Guid UploadId) : ICommand;

/// <summary>Kiểm bằng <see cref="QuarantineInspector"/> rồi ghi ready/rejected. Message giao lại khi đã có kết quả thì bỏ qua.</summary>
/// <param name="uploads">Repository upload.</param>
/// <param name="inspector">Bộ kiểm quarantine.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class InspectFileUploadHandler(IFileUploadRepository uploads, QuarantineInspector inspector, TimeProvider time)
    : ICommandHandler<InspectFileUpload>
{
    /// <inheritdoc/>
    /// <returns>Thành công (kể cả upload không còn hoặc đã có kết quả); lỗi xung đột phiên bản.</returns>
    /// <remarks>Lỗi kho/ClamAV ném ra: transaction rollback, Wolverine thử lại.</remarks>
    public async ValueTask<Result> Handle(InspectFileUpload command, CancellationToken cancellationToken)
    {
        // Không có upload (message mồ côi) hoặc đã có kết quả (giao lại): không còn gì để kiểm, thử lại cũng vô ích.
        if (await uploads.GetForUpdateAsync(command.UploadId, cancellationToken) is not { Status: UploadStatuses.Scanning } upload)
            return Result.Success();
        var outcome = await inspector.InspectAsync(new QuarantinedFile(CatalogBuckets.Of(upload.Purpose), upload.QuarantineKey, upload.ReadyKey, upload.Kind,
            upload.DeclaredSize), cancellationToken);
        upload.RecordInspection(outcome.RejectReason, outcome.Size, outcome.Sha256, time.GetUtcNow());
        return await uploads.UpdateAsync(upload, upload.Version, cancellationToken);
    }
}
