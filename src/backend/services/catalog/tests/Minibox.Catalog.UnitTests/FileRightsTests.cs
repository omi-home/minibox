using Minibox.Catalog.Domain.Aggregates.Files;
using Minibox.Catalog.Domain.Aggregates.Uploads;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>Hồ sơ nguồn, ba quyền tách riêng và giấy phép bán kèm file (BRD §4.2).</summary>
public sealed class FileRightsTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);
    static readonly DateOnly Today = DateOnly.FromDateTime(Now.UtcDateTime);

    static DigitalFile NewFile()
    {
        var upload = FileUpload.Create(UploadPurposes.PrintFile, "den.stl", "model/stl", "stl", 1000, "staff-1", Now).Value;
        upload.Complete(Now);
        upload.RecordInspection(null, 1000, new string('a', 64), Now);
        return DigitalFile.Create(Guid.CreateVersion7(), null, "Đèn ngủ", upload, "staff-1", Now).Value;
    }

    static FileSource Licensed(bool print = true, bool distribute = true, bool grant = false, Guid? evidence = null, bool shareAlike = false,
        string? attribution = null, DateOnly? validUntil = null) =>
        new(SourceKinds.Licensed, "Tác giả A", "https://example.com/model/1", "Thương mại có giới hạn", evidence ?? Guid.CreateVersion7(), validUntil,
            "Bán bản in, tối đa 1000 bản", attribution, print, distribute, grant, shareAlike);

    [Fact(DisplayName = "ac242_3: nguồn bên thứ ba thiếu hồ sơ, bằng chứng, quyền in để bán hoặc hết hạn thì chặn xuất bản; tự thiết kế không cần")]
    public void ac242_3_third_party_needs_evidence_and_rights()
    {
        var file = NewFile();
        Assert.Equal(DigitalFileErrors.RightsMissing, file.PublishBlocker(Today));

        Assert.True(file.SetRights(new FileSource(SourceKinds.Own, null, null, null, null, null, null, null, false, false, false, false), null).IsSuccess);
        Assert.Null(file.PublishBlocker(Today));

        foreach (var weak in new[] { Licensed() with { EvidenceUploadId = null }, Licensed(print: false), Licensed(validUntil: Today.AddDays(-1)),
                     Licensed() with { Kind = SourceKinds.Free, PrintForSale = false } })
        {
            Assert.True(file.SetRights(weak, null).IsSuccess);
            Assert.Equal(DigitalFileErrors.RightsMissing, file.PublishBlocker(Today));
        }

        Assert.True(file.SetRights(Licensed(validUntil: Today), new SaleLicense(SaleLicenseKinds.Personal, true, false)).IsSuccess);
        Assert.Null(file.PublishBlocker(Today));
        Assert.IsType<DigitalFileRightsChanged>(file.DomainEvents[^1]);
    }

    [Fact(DisplayName = "ac242_5: giấy phép bán kèm file không rộng hơn nguồn và không hẹp hơn trái phép (ghi công, chia sẻ tương tự)")]
    public void ac242_5_sale_license_within_source()
    {
        var file = NewFile();
        var personal = new SaleLicense(SaleLicenseKinds.Personal, true, false);
        var commercial = personal with { Kind = SaleLicenseKinds.Commercial };

        // Rộng hơn: bán file khi nguồn không cho phân phối; cho người mua in bán khi nguồn không cấp; cho người mua chia sẻ file.
        Assert.Equal(DigitalFileErrors.LicenseBroaderThanSource, file.SetRights(Licensed(distribute: false), personal).Error);
        Assert.Equal(DigitalFileErrors.LicenseBroaderThanSource, file.SetRights(Licensed(), commercial).Error);
        Assert.Equal(DigitalFileErrors.LicenseBroaderThanSource, file.SetRights(Licensed(), personal with { ForbidRedistribution = false }).Error);
        // Hẹp hơn trái phép: bỏ ghi công nguồn yêu cầu; cấm chia sẻ khi nguồn buộc chia sẻ tương tự.
        Assert.Equal(DigitalFileErrors.LicenseNarrowerThanSource, file.SetRights(Licensed(attribution: "Tác giả A, CC BY"), personal).Error);
        Assert.Equal(DigitalFileErrors.LicenseNarrowerThanSource, file.SetRights(Licensed(shareAlike: true), personal).Error);
        Assert.Null(file.Source);

        Assert.True(file.SetRights(Licensed(grant: true), commercial).IsSuccess);
        Assert.True(file.SetRights(Licensed(attribution: "Tác giả A, CC BY-SA", shareAlike: true), personal with { ForbidRedistribution = false, IncludeAttribution = true }).IsSuccess);
        Assert.True(file.SetRights(Licensed(distribute: false), null).IsSuccess); // không bán file: chỉ in để bán
        var own = new FileSource(SourceKinds.Own, null, null, null, null, null, null, null, false, false, false, false);
        Assert.True(file.SetRights(own, commercial with { ForbidRedistribution = false }).IsSuccess);
    }

    [Fact(DisplayName = "Hồ sơ nguồn bên thứ ba cần chủ sở hữu và giấy phép; loại nguồn/giấy phép, URL phải hợp lệ")]
    public void source_profile_validated()
    {
        var file = NewFile();
        Assert.Equal(DigitalFileErrors.SourceInvalid, file.SetRights(Licensed() with { Owner = " " }, null).Error);
        Assert.Equal(DigitalFileErrors.SourceInvalid, file.SetRights(Licensed() with { License = null }, null).Error);
        Assert.Equal(DigitalFileErrors.SourceInvalid, file.SetRights(Licensed() with { Kind = "stolen" }, null).Error);
        Assert.Equal(DigitalFileErrors.SourceInvalid, file.SetRights(Licensed() with { SourceUrl = "javascript:alert(1)" }, null).Error);
        Assert.Equal(DigitalFileErrors.SourceInvalid, file.SetRights(Licensed(), new SaleLicense("vip", true, false)).Error);
    }
}
