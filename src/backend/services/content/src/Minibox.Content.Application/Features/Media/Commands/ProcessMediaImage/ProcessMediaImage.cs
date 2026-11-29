using System.Security.Cryptography;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Application.Storage;
using Minibox.BuildingBlocks.Domain;
using Minibox.Content.Application.Abstractions;
using Minibox.Content.Domain.Aggregates.Media;

namespace Minibox.Content.Application.Features.Media.Commands.ProcessMediaImage;

/// <summary>Lệnh nội bộ kiểm + xử lý ảnh vừa tải; chỉ chạy từ queue <see cref="InspectUpload"/> (không có endpoint).</summary>
/// <param name="MediaId">Ảnh.</param>
public sealed record ProcessMediaImage(Guid MediaId) : ICommand;

/// <summary>Kiểm quarantine (chuyển sang <c>originals/</c>, định dạng thật, ClamAV), mã hoá lại bằng <see cref="IImageProcessor"/>, ghi mỗi bản vào
/// <c>public/{sha256}.{đuôi}</c> rồi ghi ready/rejected. Message giao lại khi đã có kết quả thì bỏ qua.</summary>
/// <param name="images">Repository ảnh.</param>
/// <param name="inspector">Bộ kiểm quarantine.</param>
/// <param name="storage">Kho object.</param>
/// <param name="processor">Bộ xử lý ảnh.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class ProcessMediaImageHandler(IMediaImageRepository images, QuarantineInspector inspector, IObjectStorage storage, IImageProcessor processor,
    TimeProvider time) : ICommandHandler<ProcessMediaImage>
{
    /// <inheritdoc/>
    /// <returns>Thành công (kể cả ảnh không còn hoặc đã có kết quả); lỗi xung đột phiên bản.</returns>
    /// <remarks>Lỗi kho/ClamAV ném ra: transaction rollback, Wolverine thử lại. Ghi lại cùng key là vô hại (tên theo hash nội dung).</remarks>
    public async ValueTask<Result> Handle(ProcessMediaImage command, CancellationToken cancellationToken)
    {
        if (await images.GetForUpdateAsync(command.MediaId, cancellationToken) is not { Status: MediaStatuses.Processing } image)
            return Result.Success();
        var outcome = await inspector.InspectAsync(new QuarantinedFile(ContentMedia.Bucket, image.QuarantineKey, image.OriginalKey, image.Kind, image.DeclaredSize),
            cancellationToken);
        if (!outcome.Accepted)
        {
            image.Reject(outcome.RejectReason!, time.GetUtcNow());
            return await images.UpdateAsync(image, image.Version, cancellationToken);
        }

        byte[] original;
        await using (var content = await storage.OpenReadAsync(ContentMedia.Bucket, image.OriginalKey, cancellationToken))
        using (var buffer = new MemoryStream((int)outcome.Size))
        {
            await content.CopyToAsync(buffer, cancellationToken);
            original = buffer.ToArray();
        }
        var processed = processor.Process(original, ContentMedia.Widths);
        if (processed.RejectReason is { } reason)
        {
            await storage.DeleteAsync(ContentMedia.Bucket, image.OriginalKey, cancellationToken);
            image.Reject(reason, time.GetUtcNow());
            return await images.UpdateAsync(image, image.Version, cancellationToken);
        }

        var renditions = new List<MediaRendition>(processed.Renditions.Count);
        foreach (var r in processed.Renditions)
        {
            var key = $"{ContentMedia.PublicPrefix}{Convert.ToHexStringLower(SHA256.HashData(r.Content))}.{r.Extension}";
            await storage.PutAsync(ContentMedia.Bucket, key, r.Content, r.ContentType, cancellationToken);
            renditions.Add(new MediaRendition(r.Width, r.Height, r.Format, key, r.Content.LongLength));
        }
        image.MarkReady(outcome.Sha256!, processed.Width, processed.Height, renditions, time.GetUtcNow());
        return await images.UpdateAsync(image, image.Version, cancellationToken);
    }
}
