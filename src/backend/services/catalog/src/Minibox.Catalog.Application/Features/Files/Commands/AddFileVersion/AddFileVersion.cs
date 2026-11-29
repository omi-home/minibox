using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Files;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Files.Commands.AddFileVersion;

/// <summary>Lệnh thêm phiên bản mới cho file số (bản cũ giữ nguyên); cần quyền <see cref="CatalogPermissions.FileManage"/>.</summary>
/// <param name="FileId">File số.</param>
/// <param name="UploadId">Upload file in đã đạt kiểm.</param>
/// <param name="Version">Phiên bản bản ghi lúc tải (chặn hai người thêm cùng lúc).</param>
public sealed record AddFileVersion(Guid FileId, Guid UploadId, long Version) : ICommand<int>, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.FileManage;
}

/// <summary>Thêm qua <see cref="DigitalFile.AddVersion"/>.</summary>
/// <param name="files">Repository file số.</param>
/// <param name="uploads">Repository upload.</param>
/// <param name="user">Người gọi.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class AddFileVersionHandler(IDigitalFileRepository files, IFileUploadRepository uploads, ICurrentUser user, TimeProvider time)
    : ICommandHandler<AddFileVersion, int>
{
    /// <inheritdoc/>
    /// <returns>Số phiên bản mới; lỗi <see cref="DigitalFileErrors.NotFound"/>, <see cref="DigitalFileErrors.UploadNotReady"/>,
    /// <see cref="DigitalFileErrors.UploadAlreadyUsed"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result<int>> Handle(AddFileVersion command, CancellationToken cancellationToken)
    {
        if (await files.GetAsync(command.FileId, cancellationToken) is not { } file)
            return DigitalFileErrors.NotFound;
        if (await uploads.GetAsync(command.UploadId, cancellationToken) is not { } upload)
            return DigitalFileErrors.UploadNotReady;
        if (await files.UploadUsedAsync(upload.Id, cancellationToken))
            return DigitalFileErrors.UploadAlreadyUsed;
        var added = file.AddVersion(upload, user.UserId ?? "system", time.GetUtcNow());
        if (added.IsFailure)
            return added.Error;
        var saved = await files.UpdateAsync(file, command.Version, cancellationToken);
        return saved.IsFailure ? saved.Error : added.Value.Number;
    }
}
