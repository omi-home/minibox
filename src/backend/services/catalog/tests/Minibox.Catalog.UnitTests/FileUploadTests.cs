using Minibox.Catalog.Domain.Aggregates.Uploads;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.UnitTests;

public sealed class FileUploadTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 8, 0, 0, TimeSpan.Zero);

    static FileUpload New() => FileUpload.Create(UploadPurposes.PrintFile, "den.stl", "model/stl", "stl", 1000, "staff-1", Now).Value;

    [Theory(DisplayName = "Tạo upload: tên file hợp lệ, loại theo mục đích (file in STL/3MF/STEP, căn cứ PNG/JPEG/PDF), dung lượng 1..100 MiB")]
    [InlineData("", "stl", 10L, "Upload.FileNameInvalid")]
    [InlineData("../x.stl", "stl", 10L, "Upload.FileNameInvalid")]
    [InlineData("a\nb.stl", "stl", 10L, "Upload.FileNameInvalid")]
    [InlineData("x.exe", null, 10L, "Upload.TypeNotAllowed")]
    [InlineData("x.png", "png", 10L, "Upload.TypeNotAllowed")] // ảnh không phải file in
    [InlineData("x.stl", "stl", 0L, "Upload.SizeInvalid")]
    [InlineData("x.stl", "stl", FileUpload.MaxBytes + 1, "Upload.SizeInvalid")]
    public void create_validates(string name, string? kind, long size, string code) =>
        Assert.Equal(code, FileUpload.Create(UploadPurposes.PrintFile, name, "x", kind, size, "staff-1", Now).Error.Code);

    [Fact(DisplayName = "Upload tệp căn cứ: nhận PNG/JPEG/PDF, không nhận file in; mục đích lạ bị từ chối")]
    public void evidence_purpose_kinds()
    {
        Assert.True(FileUpload.Create(UploadPurposes.Evidence, "kq.pdf", "application/pdf", "pdf", 10, "staff-1", Now).IsSuccess);
        Assert.Equal(UploadErrors.TypeNotAllowed, FileUpload.Create(UploadPurposes.Evidence, "x.stl", "model/stl", "stl", 10, "staff-1", Now).Error);
        Assert.Equal(UploadErrors.PurposeInvalid, FileUpload.Create("avatar", "x.png", "image/png", "png", 10, "staff-1", Now).Error);
    }

    [Fact(DisplayName = "Upload mới chờ tải, key quarantine/ và files/ suy từ Id")]
    public void new_upload_is_pending()
    {
        var upload = New();
        Assert.Equal(UploadStatuses.Pending, upload.Status);
        Assert.Equal($"quarantine/{upload.Id}", upload.QuarantineKey);
        Assert.Equal($"files/{upload.Id}", upload.ReadyKey);
    }

    [Fact(DisplayName = "Báo xong: pending → scanning phát FileUploadCompleted một lần; gọi lại không phát thêm")]
    public void complete_is_idempotent()
    {
        var upload = New();
        Assert.True(upload.Complete(Now).IsSuccess);
        Assert.True(upload.Complete(Now).IsSuccess);
        Assert.Equal(UploadStatuses.Scanning, upload.Status);
        Assert.IsType<FileUploadCompleted>(Assert.Single(upload.DomainEvents));
    }

    [Fact(DisplayName = "Kết quả kiểm đạt → ready kèm SHA-256; không đạt → rejected kèm lý do; đã có kết quả thì không báo xong/ghi lại được")]
    public void inspection_outcome()
    {
        var ok = New();
        ok.Complete(Now);
        Assert.True(ok.RecordInspection(null, 1000, new string('a', 64), Now));
        Assert.Equal((UploadStatuses.Ready, new string('a', 64)), (ok.Status, ok.Sha256));
        Assert.False(ok.RecordInspection("infected", 0, null, Now));
        Assert.Equal(UploadErrors.AlreadyInspected, ok.Complete(Now).Error);

        var bad = New();
        Assert.False(bad.RecordInspection("infected", 0, null, Now)); // chưa báo xong thì chưa kiểm
        bad.Complete(Now);
        Assert.True(bad.RecordInspection("infected", 0, null, Now));
        Assert.Equal((UploadStatuses.Rejected, "infected"), (bad.Status, bad.RejectReason));
        Assert.IsType<FileUploadRejected>(bad.DomainEvents[^1]);
    }
}
