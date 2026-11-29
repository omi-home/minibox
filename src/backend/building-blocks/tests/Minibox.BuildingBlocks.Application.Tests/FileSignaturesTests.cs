using System.Text;
using Minibox.BuildingBlocks.Application.Storage;

namespace Minibox.BuildingBlocks.Application.Tests;

public sealed class FileSignaturesTests
{
    static byte[] BinaryStl(uint triangles)
    {
        var bytes = new byte[84 + 50 * triangles];
        Encoding.ASCII.GetBytes("solid but binary").CopyTo(bytes, 0); // header ghi "solid" vẫn phải nhận là nhị phân
        BitConverter.GetBytes(triangles).CopyTo(bytes, 80);
        return bytes;
    }

    static string? Detect(byte[] content) => FileSignatures.Detect(content.AsSpan(0, Math.Min(content.Length, FileSignatures.HeaderLength)), content.Length);

    [Fact(DisplayName = "Nhận dạng theo nội dung: STL nhị phân (đúng công thức dung lượng)/ASCII, 3MF, STEP, PNG, JPEG, PDF")]
    public void detects_real_format()
    {
        Assert.Equal("stl", Detect(BinaryStl(3)));
        Assert.Equal("stl", Detect("  solid cube\nfacet normal 0 0 1\n"u8.ToArray()));
        Assert.Equal("3mf", Detect([.. "PK\x03\x04"u8, 1, 2, 3]));
        Assert.Equal("step", Detect("ISO-10303-21;\nHEADER;"u8.ToArray()));
        Assert.Equal("png", Detect([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0]));
        Assert.Equal("jpeg", Detect([0xFF, 0xD8, 0xFF, 0xE0]));
        Assert.Equal("pdf", Detect("%PDF-1.7"u8.ToArray()));
    }

    [Fact(DisplayName = "Không nhận dạng: file thực thi, văn bản thường, STL nhị phân bị cắt cụt, file rỗng")]
    public void rejects_unknown_or_truncated()
    {
        Assert.Null(Detect("MZ\x90\0"u8.ToArray()));
        Assert.Null(Detect("hello"u8.ToArray()));
        Assert.Null(Detect(BinaryStl(3)[..^10].Select(b => b == (byte)'s' ? (byte)'x' : b).ToArray()));
        Assert.Null(Detect([]));
    }

    [Fact(DisplayName = "Content-Type ↔ loại: không phân biệt hoa thường, loại lạ trả null")]
    public void kind_of_content_type()
    {
        Assert.Equal("stl", FileSignatures.KindOf("MODEL/STL"));
        Assert.Null(FileSignatures.KindOf("application/x-msdownload"));
    }
}
