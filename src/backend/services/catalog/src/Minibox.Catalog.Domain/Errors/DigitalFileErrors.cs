using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.Files;

namespace Minibox.Catalog.Domain.Errors;

/// <summary>Lỗi nghiệp vụ của <see cref="DigitalFile"/>; mã ổn định cho client và ProblemDetails.</summary>
public static class DigitalFileErrors
{
    /// <summary>Không có file số theo Id.</summary>
    public static readonly Error NotFound = Error.NotFound("DigitalFile.NotFound", "Không tìm thấy file số.");

    /// <summary>Tên rỗng hoặc quá dài.</summary>
    public static readonly Error NameInvalid = Error.Validation("DigitalFile.NameInvalid", $"Tên file số 1..{DigitalFile.NameMaxLength} ký tự.");

    /// <summary>Upload không có, không phải file in hoặc chưa đạt kiểm.</summary>
    public static readonly Error UploadNotReady = Error.Validation("DigitalFile.UploadNotReady",
        "Phiên bản file phải là file in đã tải lên và đạt kiểm (status 'ready').");

    /// <summary>Upload đã là nội dung của một phiên bản khác.</summary>
    public static readonly Error UploadAlreadyUsed = Error.Conflict("DigitalFile.UploadAlreadyUsed", "Upload này đã được dùng cho một phiên bản file.");

    /// <summary>Biến thể không thuộc sản phẩm.</summary>
    public static readonly Error VariantNotInProduct = Error.Validation("DigitalFile.VariantNotInProduct", "Biến thể không thuộc sản phẩm.");

    /// <summary>Hồ sơ nguồn/giấy phép bán sai: loại không hợp lệ, nguồn bên thứ ba thiếu chủ sở hữu/giấy phép, URL không phải http(s), chữ quá dài.</summary>
    public static readonly Error SourceInvalid = Error.Validation("DigitalFile.SourceInvalid",
        $"Hồ sơ nguồn không hợp lệ: nguồn bên thứ ba cần chủ sở hữu và giấy phép, URL http(s), mỗi trường tối đa {FileSource.TextMaxLength} ký tự.");

    /// <summary>Tệp bằng chứng không có, không phải mục đích <c>evidence</c> hoặc chưa đạt kiểm.</summary>
    public static readonly Error EvidenceInvalid = Error.Validation("DigitalFile.EvidenceInvalid",
        "Bằng chứng giấy phép phải là tệp căn cứ đã tải lên và đạt kiểm (status 'ready').");

    /// <summary>Giấy phép bán cho người mua nhiều quyền hơn nguồn cấp.</summary>
    public static readonly Error LicenseBroaderThanSource = Error.Validation("DigitalFile.LicenseBroaderThanSource",
        "Giấy phép bán kèm file rộng hơn quyền của nguồn (phân phối file, cấp quyền in-bán hoặc chia sẻ lại).");

    /// <summary>Giấy phép bán bỏ điều khoản nguồn bắt buộc giữ (ghi công, chia sẻ tương tự).</summary>
    public static readonly Error LicenseNarrowerThanSource = Error.Validation("DigitalFile.LicenseNarrowerThanSource",
        "Giấy phép bán kèm file hẹp hơn trái phép so với giấy phép nguồn (thiếu ghi công hoặc cấm chia sẻ khi nguồn buộc chia sẻ tương tự).");

    /// <summary>File của sản phẩm thiếu hồ sơ nguồn, bằng chứng hoặc quyền tương ứng; chặn gửi duyệt.</summary>
    public static readonly Error RightsMissing = Error.Conflict("DigitalFile.RightsMissing",
        "File của sản phẩm thiếu hồ sơ nguồn, bằng chứng giấy phép hoặc quyền tương ứng (in để bán, phân phối file); bổ sung trước khi gửi duyệt.");
}
