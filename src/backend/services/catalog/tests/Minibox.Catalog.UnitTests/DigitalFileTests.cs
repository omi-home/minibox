using Minibox.Catalog.Domain.Aggregates.Files;
using Minibox.Catalog.Domain.Aggregates.Uploads;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

/// <summary>File số và phiên bản bất biến (BRD §4.2).</summary>
public sealed class DigitalFileTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static FileUpload Upload(char sha = 'a', string purpose = UploadPurposes.PrintFile, bool ready = true)
    {
        var (kind, type) = purpose == UploadPurposes.PrintFile ? ("stl", "model/stl") : ("pdf", "application/pdf");
        var upload = FileUpload.Create(purpose, "den.stl", type, kind, 1000, "staff-1", Now).Value;
        if (ready)
        {
            upload.Complete(Now);
            upload.RecordInspection(null, 1000, new string(sha, 64), Now);
        }
        return upload;
    }

    [Fact(DisplayName = "ac242_2: mỗi phiên bản giữ SHA-256 riêng; phiên bản mới không ghi đè bản cũ")]
    public void ac242_2_versions_are_immutable()
    {
        var file = DigitalFile.Create(Guid.CreateVersion7(), null, "Đèn ngủ", Upload('a'), "staff-1", Now).Value;
        var v1 = file.Latest;

        var v2 = file.AddVersion(Upload('b'), "staff-2", Now.AddDays(1)).Value;

        Assert.Equal([(1, new string('a', 64)), (2, new string('b', 64))], file.Versions.Select(v => (v.Number, v.Sha256)));
        Assert.Same(v1, file.Versions[0]);
        Assert.Equal(("staff-1", Now), (v1.CreatedBy, v1.CreatedAt));
        Assert.Equal(v2, file.Latest);
        Assert.IsType<DigitalFileVersionAdded>(file.DomainEvents[^1]);
    }

    [Fact(DisplayName = "Phiên bản chỉ nhận upload file in đã đạt kiểm và chưa dùng; tên 1..200 ký tự")]
    public void version_requires_ready_print_upload()
    {
        Assert.Equal(DigitalFileErrors.UploadNotReady, DigitalFile.Create(Guid.CreateVersion7(), null, "x", Upload(ready: false), "s", Now).Error);
        Assert.Equal(DigitalFileErrors.UploadNotReady, DigitalFile.Create(Guid.CreateVersion7(), null, "x", Upload(purpose: UploadPurposes.Evidence), "s", Now).Error);
        Assert.Equal(DigitalFileErrors.NameInvalid, DigitalFile.Create(Guid.CreateVersion7(), null, " ", Upload(), "s", Now).Error);

        var first = Upload();
        var file = DigitalFile.Create(Guid.CreateVersion7(), null, "x", first, "s", Now).Value;
        Assert.Equal(DigitalFileErrors.UploadAlreadyUsed, file.AddVersion(first, "s", Now).Error);
        Assert.Single(file.Versions);
    }
}
