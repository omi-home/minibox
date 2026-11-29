using Minibox.Content.Domain.Aggregates.Media;
using Minibox.Content.Domain.Errors;

namespace Minibox.Content.UnitTests;

/// <summary>Vòng đời ảnh công khai: pending → processing → ready | rejected.</summary>
public sealed class MediaImageTests
{
    static readonly DateTimeOffset Now = new(2026, 11, 29, 0, 0, 0, TimeSpan.Zero);

    static MediaImage New() => MediaImage.Create("den.jpg", "jpeg", 1000, "staff-1", Now).Value;

    [Fact(DisplayName = "Chỉ nhận PNG/JPEG/WebP ≤ 20 MiB, tên file hợp lệ; key suy từ Id")]
    public void create_validates()
    {
        Assert.Equal(MediaErrors.TypeNotAllowed, MediaImage.Create("a.pdf", "pdf", 10, "s", Now).Error);
        Assert.Equal(MediaErrors.TypeNotAllowed, MediaImage.Create("a.svg", null, 10, "s", Now).Error);
        Assert.Equal(MediaErrors.SizeInvalid, MediaImage.Create("a.png", "png", MediaImage.MaxBytes + 1, "s", Now).Error);
        Assert.Equal(MediaErrors.FileNameInvalid, MediaImage.Create("../a.png", "png", 10, "s", Now).Error);
        var image = New();
        Assert.Equal(($"quarantine/{image.Id}", $"originals/{image.Id}", MediaStatuses.Pending), (image.QuarantineKey, image.OriginalKey, image.Status));
    }

    [Fact(DisplayName = "Báo xong phát sự kiện một lần; ready ghi bản công khai; đã có kết quả thì không đổi")]
    public void lifecycle()
    {
        var image = New();
        Assert.False(image.MarkReady(new string('a', 64), 10, 10, [new MediaRendition(10, 10, "webp", "public/x.webp", 5)], Now));
        Assert.True(image.Complete(Now).IsSuccess);
        Assert.True(image.Complete(Now).IsSuccess);
        Assert.Single(image.DomainEvents.OfType<MediaUploadCompleted>());
        Assert.False(image.MarkReady(new string('a', 64), 10, 10, [], Now));

        Assert.True(image.MarkReady(new string('a', 64), 800, 600, [new MediaRendition(320, 240, "webp", "public/x.webp", 5)], Now));
        Assert.Equal((MediaStatuses.Ready, 800, 600), (image.Status, image.Width, image.Height));
        Assert.Single(image.Renditions);
        Assert.False(image.Reject("infected", Now));
        Assert.Equal(MediaErrors.AlreadyProcessed, image.Complete(Now).Error);

        var bad = New();
        bad.Complete(Now);
        Assert.True(bad.Reject("undecodable", Now));
        Assert.Equal((MediaStatuses.Rejected, "undecodable"), (bad.Status, bad.RejectReason));
        Assert.Empty(bad.Renditions);
    }
}
