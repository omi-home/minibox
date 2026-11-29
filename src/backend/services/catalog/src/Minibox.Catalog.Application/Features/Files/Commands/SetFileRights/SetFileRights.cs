using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Files;
using Minibox.Catalog.Domain.Aggregates.Uploads;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Files.Commands.SetFileRights;

/// <summary>Lệnh đặt hồ sơ nguồn, ba quyền và giấy phép bán kèm file (thay bộ cũ); cần quyền <see cref="CatalogPermissions.FileManage"/>.</summary>
/// <param name="FileId">File số.</param>
/// <param name="Source">Hồ sơ nguồn.</param>
/// <param name="License">Giấy phép bán kèm file; <c>null</c> = không bán/phân phối file.</param>
/// <param name="Version">Phiên bản bản ghi file lúc tải.</param>
public sealed record SetFileRights(Guid FileId, FileSourceDto Source, SaleLicenseDto? License, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.FileManage;
}

/// <summary>Kiểm tệp bằng chứng (có, mục đích <c>evidence</c>, đã <c>ready</c>) rồi đặt qua <see cref="DigitalFile.SetRights"/>.</summary>
/// <param name="files">Repository file số.</param>
/// <param name="uploads">Repository upload.</param>
public sealed class SetFileRightsHandler(IDigitalFileRepository files, IFileUploadRepository uploads) : ICommandHandler<SetFileRights>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="DigitalFileErrors.NotFound"/>, <see cref="DigitalFileErrors.EvidenceInvalid"/>, lỗi của
    /// <see cref="DigitalFile.SetRights"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(SetFileRights command, CancellationToken cancellationToken)
    {
        if (await files.GetAsync(command.FileId, cancellationToken) is not { } file)
            return DigitalFileErrors.NotFound;
        if (command.Source is not { } s)
            return DigitalFileErrors.SourceInvalid;
        if (s.EvidenceUploadId is { } evidence
            && await uploads.GetAsync(evidence, cancellationToken) is not { Purpose: UploadPurposes.Evidence, Status: UploadStatuses.Ready })
            return DigitalFileErrors.EvidenceInvalid;
        var source = new FileSource(s.Kind, Blank(s.Owner), Blank(s.SourceUrl), Blank(s.License), s.EvidenceUploadId, s.ValidUntil, Blank(s.Scope),
            Blank(s.Attribution), s.PrintForSale, s.DistributeFile, s.GrantBuyerPrintForSale, s.ShareAlike);
        var license = command.License is { } l ? new SaleLicense(l.Kind, l.ForbidRedistribution, l.IncludeAttribution) : null;
        var set = file.SetRights(source, license);
        return set.IsFailure ? set : await files.UpdateAsync(file, command.Version, cancellationToken);
    }

    static string? Blank(string? text) => string.IsNullOrWhiteSpace(text) ? null : text.Trim();
}
