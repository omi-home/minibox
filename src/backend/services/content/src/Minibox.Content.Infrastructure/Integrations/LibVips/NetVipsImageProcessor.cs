using Minibox.Content.Application.Abstractions;
using NetVips;

namespace Minibox.Content.Infrastructure.Integrations.LibVips;

/// <summary>Xử lý ảnh bằng libvips (NetVips): <c>thumbnail</c> xoay theo EXIF và đưa về sRGB, rồi mã hoá lại AVIF/WebP/JPEG với
/// <c>keep=none</c> — không giữ EXIF/GPS, XMP, IPTC, ICC.</summary>
public sealed class NetVipsImageProcessor : IImageProcessor
{
    // libvips VIPS_MAX_COORD: đặt chiều cao "không giới hạn" để thumbnail chỉ khống chế chiều rộng.
    const int Unbounded = 10_000_000;

    /// <inheritdoc/>
    public ProcessedImage Process(byte[] original, IReadOnlyList<int> widths)
    {
        int width, height;
        try
        {
            // Chỉ đọc header: kiểm số điểm ảnh trước khi giải mã toàn bộ (chặn decompression bomb).
            using var probe = Image.NewFromBuffer(original, access: Enums.Access.Sequential);
            if ((long)probe.Width * probe.Height > ContentMedia.MaxPixels)
                return Rejected(ProcessedImage.RejectTooLarge);
            using var upright = probe.Autorot();
            (width, height) = (upright.Width, upright.Height);
        }
        catch (VipsException)
        {
            return Rejected(ProcessedImage.RejectUndecodable);
        }

        var renditions = new List<EncodedImage>();
        try
        {
            foreach (var target in widths.Select(w => Math.Min(w, width)).Distinct().Order())
            {
                // thumbnail đọc tuần tự (chỉ đọc được một lần): đưa vào bộ nhớ rồi mới mã hoá ba định dạng.
                using var streamed = Image.ThumbnailBuffer(original, target, height: Unbounded, size: Enums.Size.Down, failOn: Enums.FailOn.Error);
                using var thumb = streamed.CopyMemory();
                renditions.Add(Encode(thumb, "avif", "avif", "image/avif",
                    i => i.HeifsaveBuffer(q: 55, compression: Enums.ForeignHeifCompression.Av1, effort: 2, keep: Enums.ForeignKeep.None)));
                renditions.Add(Encode(thumb, "webp", "webp", "image/webp", i => i.WebpsaveBuffer(q: 80, keep: Enums.ForeignKeep.None)));
                using var flat = thumb.HasAlpha() ? thumb.Flatten(background: [255, 255, 255]) : thumb.Copy();
                renditions.Add(Encode(flat, "jpeg", "jpg", "image/jpeg",
                    i => i.JpegsaveBuffer(q: 82, interlace: true, optimizeCoding: true, keep: Enums.ForeignKeep.None)));
            }
        }
        catch (VipsException)
        {
            return Rejected(ProcessedImage.RejectUndecodable);
        }
        return new ProcessedImage(null, width, height, renditions);
    }

    static EncodedImage Encode(Image image, string format, string extension, string contentType, Func<Image, byte[]> save) =>
        new(image.Width, image.Height, format, extension, contentType, save(image));

    static ProcessedImage Rejected(string reason) => new(reason, 0, 0, []);
}
