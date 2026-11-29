using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.Uploads;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Domain.Aggregates.Files;

/// <summary>Một phiên bản của file số: bất biến, nội dung là object <c>files/{UploadId}</c> đã đạt kiểm ở bucket <c>catalog-files</c>.</summary>
public sealed class FileVersion
{
    FileVersion(Guid id) => Id = id;

    internal FileVersion(Guid id, int number, FileUpload upload, string createdBy, DateTimeOffset now) : this(id)
    {
        (Number, UploadId, Sha256, Size, Kind, FileName, CreatedBy, CreatedAt) =
            (number, upload.Id, upload.Sha256!, upload.DeclaredSize, upload.Kind, upload.FileName, createdBy, now);
    }

    /// <summary>Id (UUIDv7).</summary>
    public Guid Id { get; private set; }

    /// <summary>Số phiên bản, tăng dần từ 1.</summary>
    public int Number { get; private set; }

    /// <summary>Upload chứa nội dung (mỗi upload chỉ thuộc một phiên bản).</summary>
    public Guid UploadId { get; private set; }

    /// <summary>SHA-256 (hex thường) của nội dung.</summary>
    public string Sha256 { get; private set; } = "";

    /// <summary>Dung lượng (byte).</summary>
    public long Size { get; private set; }

    /// <summary>Định dạng thật (<c>stl</c>, <c>3mf</c>, <c>step</c>).</summary>
    public string Kind { get; private set; } = "";

    /// <summary>Tên file gốc.</summary>
    public string FileName { get; private set; } = "";

    /// <summary>Người thêm phiên bản (<c>sub</c>).</summary>
    public string CreatedBy { get; private set; } = "";

    /// <summary>Lúc thêm.</summary>
    public DateTimeOffset CreatedAt { get; private set; }
}

/// <summary>Đã tạo file số kèm phiên bản 1.</summary>
/// <param name="FileId">File.</param>
/// <param name="ProductId">Sản phẩm liên kết.</param>
/// <param name="VariantId">Biến thể liên kết; <c>null</c> = cả sản phẩm.</param>
/// <param name="Name">Tên.</param>
/// <param name="UploadId">Upload của phiên bản 1.</param>
/// <param name="Sha256">SHA-256 phiên bản 1.</param>
public sealed record DigitalFileCreated(Guid FileId, Guid ProductId, Guid? VariantId, string Name, Guid UploadId, string Sha256) : IDomainEvent;

/// <summary>Đã thêm phiên bản mới (bản cũ giữ nguyên).</summary>
/// <param name="FileId">File.</param>
/// <param name="Number">Số phiên bản mới.</param>
/// <param name="UploadId">Upload của phiên bản.</param>
/// <param name="Sha256">SHA-256.</param>
public sealed record DigitalFileVersionAdded(Guid FileId, int Number, Guid UploadId, string Sha256) : IDomainEvent;

/// <summary>Đã đặt hồ sơ nguồn/quyền/giấy phép bán của file.</summary>
/// <param name="FileId">File.</param>
/// <param name="Source">Hồ sơ nguồn mới.</param>
/// <param name="License">Giấy phép bán mới; <c>null</c> = không bán/phân phối file.</param>
public sealed record DigitalFileRightsChanged(Guid FileId, FileSource Source, SaleLicense? License) : IDomainEvent;

/// <summary>File số (BRD §4.2): đối tượng độc lập liên kết sản phẩm/biến thể, không phải cột đính kèm công khai; bảng <c>digital_file</c>,
/// phiên bản ở <c>file_version</c> (chỉ ghi thêm).</summary>
/// <remarks>Phiên bản mới không ghi đè bản cũ: chỉ thêm, không sửa/xoá. Hồ sơ nguồn ở <c>file_source</c>, giấy phép bán ở <c>file_sale_license</c>.</remarks>
public sealed class DigitalFile : AggregateRoot<Guid>
{
    /// <summary>Độ dài tối đa của tên.</summary>
    public const int NameMaxLength = 200;

    readonly List<FileVersion> _versions = [];

    DigitalFile(Guid id) : base(id) { }

    /// <summary>Sản phẩm liên kết.</summary>
    public Guid ProductId { get; private set; }

    /// <summary>Biến thể liên kết; <c>null</c> = dùng cho cả sản phẩm.</summary>
    public Guid? VariantId { get; private set; }

    /// <summary>Tên hiển thị trong quản trị.</summary>
    public string Name { get; private set; } = "";

    /// <summary>Lúc tạo.</summary>
    public DateTimeOffset CreatedAt { get; private set; }

    /// <summary>Phiên bản (cột <c>version</c>).</summary>
    public long Version { get; private set; }

    /// <summary>Các phiên bản theo số tăng dần.</summary>
    public IReadOnlyList<FileVersion> Versions => _versions;

    /// <summary>Hồ sơ nguồn và ba quyền; <c>null</c> = chưa khai.</summary>
    public FileSource? Source { get; private set; }

    /// <summary>Giấy phép bán kèm file; <c>null</c> = file không bán/phân phối cho người mua.</summary>
    public SaleLicense? License { get; private set; }

    /// <summary>Phiên bản mới nhất.</summary>
    public FileVersion Latest => _versions[^1];

    /// <summary>Tạo file số với phiên bản 1 từ upload file in đã đạt kiểm.</summary>
    /// <param name="productId">Sản phẩm (đã kiểm tồn tại).</param>
    /// <param name="variantId">Biến thể thuộc sản phẩm (đã kiểm), hoặc <c>null</c>.</param>
    /// <param name="name">Tên, 1..<see cref="NameMaxLength"/> ký tự.</param>
    /// <param name="upload">Upload mục đích <c>print_file</c>, trạng thái <c>ready</c>.</param>
    /// <param name="createdBy">Người tạo.</param>
    /// <param name="now">Thời điểm.</param>
    /// <returns>File mới; lỗi <see cref="DigitalFileErrors.NameInvalid"/> hoặc <see cref="DigitalFileErrors.UploadNotReady"/>.</returns>
    public static Result<DigitalFile> Create(Guid productId, Guid? variantId, string name, FileUpload upload, string createdBy, DateTimeOffset now)
    {
        name = name?.Trim() ?? "";
        if (name.Length is 0 or > NameMaxLength)
            return DigitalFileErrors.NameInvalid;
        if (!Usable(upload))
            return DigitalFileErrors.UploadNotReady;
        var file = new DigitalFile(Guid.CreateVersion7(now)) { ProductId = productId, VariantId = variantId, Name = name, CreatedAt = now };
        file._versions.Add(new FileVersion(Guid.CreateVersion7(now), 1, upload, createdBy, now));
        file.Raise(new DigitalFileCreated(file.Id, productId, variantId, name, upload.Id, upload.Sha256!));
        return file;
    }

    /// <summary>Thêm phiên bản mới từ upload file in đã đạt kiểm; bản cũ giữ nguyên.</summary>
    /// <param name="upload">Upload mục đích <c>print_file</c>, trạng thái <c>ready</c>, chưa dùng ở phiên bản nào của file.</param>
    /// <param name="createdBy">Người thêm.</param>
    /// <param name="now">Thời điểm.</param>
    /// <returns>Phiên bản mới; lỗi <see cref="DigitalFileErrors.UploadNotReady"/> hoặc <see cref="DigitalFileErrors.UploadAlreadyUsed"/>.</returns>
    public Result<FileVersion> AddVersion(FileUpload upload, string createdBy, DateTimeOffset now)
    {
        if (!Usable(upload))
            return DigitalFileErrors.UploadNotReady;
        if (_versions.Any(v => v.UploadId == upload.Id))
            return DigitalFileErrors.UploadAlreadyUsed;
        var version = new FileVersion(Guid.CreateVersion7(now), Latest.Number + 1, upload, createdBy, now);
        _versions.Add(version);
        Raise(new DigitalFileVersionAdded(Id, version.Number, upload.Id, version.Sha256));
        return version;
    }

    /// <summary>Đặt hồ sơ nguồn, ba quyền và giấy phép bán kèm file (thay bộ cũ).</summary>
    /// <param name="source">Hồ sơ nguồn; tệp bằng chứng (nếu có) đã được kiểm là upload <c>evidence</c> đạt kiểm.</param>
    /// <param name="license">Giấy phép bán, hoặc <c>null</c> nếu không bán/phân phối file.</param>
    /// <returns>Thành công; lỗi <see cref="DigitalFileErrors.SourceInvalid"/>, <see cref="DigitalFileErrors.LicenseBroaderThanSource"/>
    /// hoặc <see cref="DigitalFileErrors.LicenseNarrowerThanSource"/>.</returns>
    /// <remarks>Không rộng hơn nguồn: bán file cần quyền phân phối, giấy phép thương mại cần quyền cấp in-bán, bỏ điều khoản cấm chia sẻ chỉ khi
    /// tự thiết kế hoặc nguồn chia sẻ tương tự. Không hẹp hơn trái phép: giữ ghi công nguồn yêu cầu, không cấm chia sẻ khi nguồn chia sẻ tương tự.
    /// Thiếu bằng chứng/quyền in để bán vẫn lưu được nhưng chặn xuất bản (<see cref="PublishBlocker"/>).</remarks>
    public Result SetRights(FileSource source, SaleLicense? license)
    {
        if (source is null || !source.Valid() || (license is not null && !SaleLicenseKinds.All.Contains(license.Kind ?? "")))
            return DigitalFileErrors.SourceInvalid;
        if (license is not null)
        {
            if (!source.Grants(source.DistributeFile)
                || (license.Kind == SaleLicenseKinds.Commercial && !source.Grants(source.GrantBuyerPrintForSale))
                || (!license.ForbidRedistribution && source.ThirdParty && !source.ShareAlike))
                return DigitalFileErrors.LicenseBroaderThanSource;
            if (source.ThirdParty && ((source.ShareAlike && license.ForbidRedistribution) || (source.Attribution is not null && !license.IncludeAttribution)))
                return DigitalFileErrors.LicenseNarrowerThanSource;
        }
        (Source, License) = (source, license);
        Raise(new DigitalFileRightsChanged(Id, source, license));
        return Result.Success();
    }

    /// <summary>Kiểm file có đủ hồ sơ/quyền để sản phẩm dùng nó được xuất bản.</summary>
    /// <param name="today">Ngày hiện tại (so với hạn quyền).</param>
    /// <returns><c>null</c> nếu đủ; <see cref="DigitalFileErrors.RightsMissing"/> khi chưa khai nguồn, hoặc nguồn bên thứ ba thiếu bằng chứng,
    /// thiếu quyền in để bán, đã hết hạn, hay có giấy phép bán mà thiếu quyền phân phối.</returns>
    public Error? PublishBlocker(DateOnly today) =>
        Source is not { } s
        || (s.ThirdParty && (s.EvidenceUploadId is null || !s.PrintForSale || s.ValidUntil < today || (License is not null && !s.DistributeFile)))
            ? DigitalFileErrors.RightsMissing
            : null;

    static bool Usable(FileUpload upload) => upload is { Purpose: UploadPurposes.PrintFile, Status: UploadStatuses.Ready, Sha256: not null };
}
