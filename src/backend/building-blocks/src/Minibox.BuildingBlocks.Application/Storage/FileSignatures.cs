using System.Buffers.Binary;

namespace Minibox.BuildingBlocks.Application.Storage;

/// <summary>Nhận dạng định dạng thật theo nội dung (magic bytes / cấu trúc), không tin tên file hay <c>Content-Type</c> client gửi.</summary>
public static class FileSignatures
{
    /// <summary>Số byte đầu cần đọc để nhận dạng.</summary>
    public const int HeaderLength = 512;

    /// <summary>Loại file hỗ trợ ↔ <c>Content-Type</c> chuẩn.</summary>
    public static readonly IReadOnlyDictionary<string, string> ContentTypes = new Dictionary<string, string>
    {
        ["stl"] = "model/stl",
        ["3mf"] = "model/3mf",
        ["step"] = "model/step",
        ["png"] = "image/png",
        ["jpeg"] = "image/jpeg",
        ["webp"] = "image/webp",
        ["pdf"] = "application/pdf",
    };

    /// <summary>Loại file theo <c>Content-Type</c>.</summary>
    /// <param name="contentType">Giá trị client khai.</param>
    /// <returns>Loại, hoặc <c>null</c> nếu không hỗ trợ.</returns>
    public static string? KindOf(string contentType) =>
        ContentTypes.FirstOrDefault(p => string.Equals(p.Value, contentType, StringComparison.OrdinalIgnoreCase)).Key;

    /// <summary>Nhận dạng loại file.</summary>
    /// <param name="header">Tối đa <see cref="HeaderLength"/> byte đầu.</param>
    /// <param name="size">Tổng dung lượng (STL nhị phân: 84 + 50 × số tam giác).</param>
    /// <returns>Loại trong <see cref="ContentTypes"/>, hoặc <c>null</c> nếu không nhận ra.</returns>
    public static string? Detect(ReadOnlySpan<byte> header, long size)
    {
        if (header.StartsWith((ReadOnlySpan<byte>)[0x89, (byte)'P', (byte)'N', (byte)'G', 0x0D, 0x0A, 0x1A, 0x0A])) return "png";
        if (header.StartsWith((ReadOnlySpan<byte>)[0xFF, 0xD8, 0xFF])) return "jpeg";
        if (header.Length >= 12 && header.StartsWith("RIFF"u8) && header[8..12].SequenceEqual("WEBP"u8)) return "webp";
        if (header.StartsWith("%PDF-"u8)) return "pdf";
        if (header.StartsWith("PK\x03\x04"u8)) return "3mf"; // 3MF là gói OPC (zip)
        if (header.StartsWith("ISO-10303-21;"u8)) return "step";
        // STL nhị phân kiểm trước: header 80 byte tự do, có file ghi "solid" ở đó.
        if (header.Length >= 84 && size == 84 + 50L * BinaryPrimitives.ReadUInt32LittleEndian(header[80..84])) return "stl";
        if (header.TrimStart(" \t\r\n"u8).StartsWith("solid"u8)) return "stl";
        return null;
    }
}
