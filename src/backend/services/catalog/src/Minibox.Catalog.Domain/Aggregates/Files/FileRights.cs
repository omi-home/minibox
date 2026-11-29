namespace Minibox.Catalog.Domain.Aggregates.Files;

/// <summary>Loại nguồn thiết kế của file (BRD §4.2).</summary>
public static class SourceKinds
{
    /// <summary>Tự thiết kế: cửa hàng có mọi quyền.</summary>
    public const string Own = "own";

    /// <summary>Thuê thiết kế (quyền theo hợp đồng).</summary>
    public const string Commissioned = "commissioned";

    /// <summary>Mua giấy phép.</summary>
    public const string Licensed = "licensed";

    /// <summary>File miễn phí được phép trên nền tảng khác; miễn phí không đồng nghĩa có đủ quyền.</summary>
    public const string Free = "free";

    /// <summary>Mọi giá trị hợp lệ.</summary>
    public static readonly IReadOnlySet<string> All = new HashSet<string> { Own, Commissioned, Licensed, Free };
}

/// <summary>Loại giấy phép bán kèm file cho người mua.</summary>
public static class SaleLicenseKinds
{
    /// <summary>Cá nhân: người mua chỉ in dùng riêng.</summary>
    public const string Personal = "personal";

    /// <summary>Thương mại: người mua được in ra bán.</summary>
    public const string Commercial = "commercial";

    /// <summary>Mọi giá trị hợp lệ.</summary>
    public static readonly IReadOnlySet<string> All = new HashSet<string> { Personal, Commercial };
}

/// <summary>Hồ sơ nguồn của file kèm ba quyền tách riêng; bảng <c>file_source</c>.</summary>
/// <param name="Kind">Loại nguồn (<see cref="SourceKinds"/>).</param>
/// <param name="Owner">Chủ sở hữu/tác giả; bắt buộc với nguồn bên thứ ba.</param>
/// <param name="SourceUrl">URL nguồn (http/https).</param>
/// <param name="License">Tên/điều khoản giấy phép nguồn; bắt buộc với nguồn bên thứ ba.</param>
/// <param name="EvidenceUploadId">Upload mục đích <c>evidence</c> lưu bằng chứng giấy phép tại thời điểm nhận.</param>
/// <param name="ValidUntil">Hết hạn quyền (còn hiệu lực hết ngày này); <c>null</c> = vô thời hạn.</param>
/// <param name="Scope">Phạm vi quyền (số bản, kênh, lãnh thổ...).</param>
/// <param name="Attribution">Nội dung ghi công nguồn yêu cầu; <c>null</c> = không yêu cầu.</param>
/// <param name="PrintForSale">Nguồn cho phép in sản phẩm để bán.</param>
/// <param name="DistributeFile">Nguồn cho phép phân phối (bán/cho tải) file.</param>
/// <param name="GrantBuyerPrintForSale">Nguồn cho phép cấp cho người mua quyền in ra bán.</param>
/// <param name="ShareAlike">Giấy phép nguồn buộc bản phân phối giữ quyền chia sẻ (kiểu CC BY-SA).</param>
public sealed record FileSource(string Kind, string? Owner, string? SourceUrl, string? License, Guid? EvidenceUploadId, DateOnly? ValidUntil,
    string? Scope, string? Attribution, bool PrintForSale, bool DistributeFile, bool GrantBuyerPrintForSale, bool ShareAlike)
{
    /// <summary>Độ dài tối đa của mỗi trường chữ.</summary>
    public const int TextMaxLength = 1000;

    /// <summary>Nguồn không phải tự thiết kế.</summary>
    public bool ThirdParty => Kind != SourceKinds.Own;

    internal bool Valid() =>
        SourceKinds.All.Contains(Kind ?? "")
        && (!ThirdParty || (!string.IsNullOrWhiteSpace(Owner) && !string.IsNullOrWhiteSpace(License)))
        && new[] { Owner, SourceUrl, License, Scope, Attribution }.All(t => t is null || t.Length <= TextMaxLength)
        && (SourceUrl is null || (Uri.TryCreate(SourceUrl, UriKind.Absolute, out var url) && url.Scheme is "http" or "https"));

    // Tự thiết kế thì có mọi quyền; bên thứ ba chỉ có quyền được khai.
    internal bool Grants(bool right) => !ThirdParty || right;
}

/// <summary>Giấy phép bán kèm file cấu hình theo file; bảng <c>file_sale_license</c>.</summary>
/// <param name="Kind">Loại (<see cref="SaleLicenseKinds"/>).</param>
/// <param name="ForbidRedistribution">Điều khoản mặc định: cấm bán/chia sẻ lại file gốc.</param>
/// <param name="IncludeAttribution">Giấy phép kèm ghi công nguồn.</param>
public sealed record SaleLicense(string Kind, bool ForbidRedistribution, bool IncludeAttribution);
