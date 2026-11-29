using System.Buffers.Binary;
using Minibox.Content.Application.Abstractions;
using Minibox.Content.Infrastructure.Integrations.LibVips;
using NetVips;

namespace Minibox.Content.IntegrationTests;

/// <summary>Xử lý ảnh thật bằng libvips (NetVips.Native): bỏ metadata, sinh kích thước.</summary>
public sealed class ImageProcessorTests
{
    static readonly NetVipsImageProcessor Processor = new();

    // EXIF tối thiểu (little-endian): IFD0 chỉ có con trỏ GPS IFD; GPS IFD có GPSLatitudeRef = N, GPSLatitude = 10° 30' 0".
    static byte[] GpsExif()
    {
        var b = new byte[6 + 80];
        "Exif\0\0"u8.CopyTo(b);
        var t = b.AsSpan(6);
        "II"u8.CopyTo(t); BinaryPrimitives.WriteUInt16LittleEndian(t[2..], 42); BinaryPrimitives.WriteUInt32LittleEndian(t[4..], 8);
        BinaryPrimitives.WriteUInt16LittleEndian(t[8..], 1);                                  // IFD0: 1 mục
        Entry(t[10..], 0x8825, 4, 1, 26);                                                     // GPSInfo → offset 26
        BinaryPrimitives.WriteUInt32LittleEndian(t[22..], 0);
        BinaryPrimitives.WriteUInt16LittleEndian(t[26..], 2);                                 // GPS IFD: 2 mục
        Entry(t[28..], 0x0001, 2, 2, 'N');                                                    // GPSLatitudeRef "N\0"
        Entry(t[40..], 0x0002, 5, 3, 56);                                                     // GPSLatitude → offset 56
        BinaryPrimitives.WriteUInt32LittleEndian(t[52..], 0);
        foreach (var (i, v) in new[] { (0, 10u), (1, 30u), (2, 0u) })
        {
            BinaryPrimitives.WriteUInt32LittleEndian(t[(56 + i * 8)..], v);
            BinaryPrimitives.WriteUInt32LittleEndian(t[(60 + i * 8)..], 1);
        }
        return b;

        static void Entry(Span<byte> e, ushort tag, ushort type, uint count, uint value)
        {
            BinaryPrimitives.WriteUInt16LittleEndian(e, tag);
            BinaryPrimitives.WriteUInt16LittleEndian(e[2..], type);
            BinaryPrimitives.WriteUInt32LittleEndian(e[4..], count);
            BinaryPrimitives.WriteUInt32LittleEndian(e[8..], value);
        }
    }

    static byte[] PhotoWithGps(int width, int height)
    {
        using var gradient = Image.Xyz(width, height)[0].Linear([255.0 / width], [0.0]).Cast(Enums.BandFormat.Uchar);
        using var rgb = gradient.Bandjoin(gradient, gradient);
        using var tagged = rgb.Mutate(m =>
        {
            m.Set(GValue.BlobType, "exif-data", GpsExif());
            m.Set(GValue.BlobType, "xmp-data", System.Text.Encoding.UTF8.GetBytes("<x:xmpmeta xmlns:x='adobe:ns:meta/'><gps>10.5</gps></x:xmpmeta>"));
        });
        return tagged.JpegsaveBuffer(keep: Enums.ForeignKeep.All);
    }

    static bool HasField(Image image, string name) => image.GetFields().Contains(name);

    [Fact(DisplayName = "ac243_1: ảnh có EXIF/GPS sau xử lý không còn EXIF, GPS, XMP ở mọi bản (AVIF/WebP/JPEG)")]
    public void ac243_1_metadata_stripped()
    {
        var input = PhotoWithGps(800, 600);
        using (var check = Image.NewFromBuffer(input))
            Assert.True(HasField(check, "exif-ifd3-GPSLatitude"), "ảnh đầu vào phải có GPS để test có nghĩa");

        var result = Processor.Process(input, ContentMedia.Widths);

        Assert.Null(result.RejectReason);
        Assert.NotEmpty(result.Renditions);
        foreach (var r in result.Renditions)
        {
            using var output = Image.NewFromBuffer(r.Content);
            var meta = output.GetFields().Where(f => f.StartsWith("exif") || f.StartsWith("xmp") || f.StartsWith("iptc")).ToArray();
            Assert.True(meta.Length == 0, $"{r.Format} {r.Width}px còn {string.Join(", ", meta)}");
            Assert.Equal(-1, r.Content.AsSpan().IndexOf("Exif\0\0"u8));
        }
    }

    [Fact(DisplayName = "ac243_2: sinh sẵn mỗi chiều rộng × AVIF/WebP/JPEG, không phóng to quá ảnh gốc, đúng tỉ lệ")]
    public void ac243_2_sizes_generated()
    {
        var result = Processor.Process(PhotoWithGps(1200, 900), ContentMedia.Widths);

        Assert.Equal((1200, 900), (result.Width, result.Height));
        Assert.Equal([320, 640, 1024, 1200], result.Renditions.Select(r => r.Width).Distinct());
        foreach (var group in result.Renditions.GroupBy(r => r.Width))
            Assert.Equal(["avif", "webp", "jpeg"], group.Select(r => r.Format));
        foreach (var r in result.Renditions)
        {
            Assert.Equal(r.Width * 3 / 4, r.Height);
            using var decoded = Image.NewFromBuffer(r.Content);
            Assert.Equal((r.Width, r.Height), (decoded.Width, decoded.Height));
        }
    }

    [Fact(DisplayName = "Ảnh hỏng hoặc quá nhiều điểm ảnh bị từ chối, không ném")]
    public void bad_images_rejected()
    {
        Assert.Equal(ProcessedImage.RejectUndecodable, Processor.Process([0xFF, 0xD8, 0xFF, .. "not a jpeg"u8], ContentMedia.Widths).RejectReason);
        using var huge = Image.Black(10_000, 6_000);
        Assert.Equal(ProcessedImage.RejectTooLarge, Processor.Process(huge.PngsaveBuffer(compression: 9), ContentMedia.Widths).RejectReason);
    }
}
