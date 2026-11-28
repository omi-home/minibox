using System.Globalization;
using System.Text;
using Minibox.Catalog.Application.Abstractions;
using QRCoder;

namespace Minibox.Catalog.Infrastructure.Integrations.Barcodes;

/// <summary>Vẽ SVG: Code 128 tập B tự sinh (bảng mẫu ISO/IEC 15417), QR lấy ma trận từ QRCoder (MIT). Mỗi vạch/khối là một <c>rect</c> theo module.</summary>
public sealed class SvgBarcodeRenderer : IBarcodeRenderer
{
    // Độ rộng vạch/khoảng của 107 ký hiệu Code 128 (0..102 dữ liệu, 103..105 start A/B/C, 106 stop).
    static readonly string[] Patterns =
    [
        "212222", "222122", "222221", "121223", "121322", "131222", "122213", "122312", "132212", "221213",
        "221312", "231212", "112232", "122132", "122231", "113222", "123122", "123221", "223211", "221132",
        "221231", "213212", "223112", "312131", "311222", "321122", "321221", "312212", "322112", "322211",
        "212123", "212321", "232121", "111323", "131123", "131321", "112313", "132113", "132311", "211313",
        "231113", "231311", "112133", "112331", "132131", "113123", "113321", "133121", "313121", "211331",
        "231131", "213113", "213311", "213131", "311123", "311321", "331121", "312113", "312311", "332111",
        "314111", "221411", "431111", "111224", "111422", "121124", "121421", "141122", "141221", "112214",
        "112412", "122114", "122411", "142112", "142211", "241211", "221114", "413111", "241112", "134111",
        "111242", "121142", "121241", "114212", "124112", "124211", "411212", "421112", "421211", "212141",
        "214121", "412121", "111143", "111341", "131141", "114113", "114311", "411113", "411311", "113141",
        "114131", "311141", "411131", "211412", "211214", "211232", "2331112",
    ];

    const int StartB = 104;
    const int Stop = 106;
    const int Quiet = 10;
    const int BarHeight = 50;

    /// <inheritdoc/>
    public string Svg(string kind, string text)
    {
        if (string.IsNullOrEmpty(text) || text.Any(c => c is < ' ' or > '~'))
            throw new ArgumentException("Chỉ nhận ASCII in được.", nameof(text));
        return kind switch
        {
            BarcodeKinds.Code128 => Code128(text),
            BarcodeKinds.Qr => Qr(text),
            _ => throw new ArgumentException("Loại mã không hợp lệ.", nameof(kind)),
        };
    }

    static string Code128(string text)
    {
        var symbols = new List<int> { StartB };
        symbols.AddRange(text.Select(c => c - ' '));
        symbols.Add((StartB + text.Select((c, i) => (c - ' ') * (i + 1)).Sum()) % 103);
        symbols.Add(Stop);

        var rects = new StringBuilder();
        var x = Quiet;
        foreach (var widths in symbols.Select(s => Patterns[s]))
            for (var i = 0; i < widths.Length; i++)
            {
                var w = widths[i] - '0';
                if (i % 2 == 0) // vị trí chẵn là vạch, lẻ là khoảng trắng
                    rects.Append(CultureInfo.InvariantCulture, $"<rect x=\"{x}\" y=\"0\" width=\"{w}\" height=\"{BarHeight}\"/>");
                x += w;
            }
        return Document(x + Quiet, BarHeight, rects.ToString());
    }

    static string Qr(string text)
    {
        using var data = new QRCodeGenerator().CreateQrCode(text, QRCodeGenerator.ECCLevel.M);
        var matrix = data.ModuleMatrix; // đã gồm vùng trống 4 module
        var rects = new StringBuilder();
        for (var y = 0; y < matrix.Count; y++)
            for (var x = 0; x < matrix.Count; x++)
            {
                if (!matrix[y][x])
                    continue;
                var start = x;
                while (x + 1 < matrix.Count && matrix[y][x + 1])
                    x++;
                rects.Append(CultureInfo.InvariantCulture, $"<rect x=\"{start}\" y=\"{y}\" width=\"{x - start + 1}\" height=\"1\"/>");
            }
        return Document(matrix.Count, matrix.Count, rects.ToString());
    }

    static string Document(int width, int height, string rects) =>
        $"<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 {width} {height}\" shape-rendering=\"crispEdges\">" +
        $"<rect width=\"{width}\" height=\"{height}\" fill=\"#fff\"/><g fill=\"#000\">{rects}</g></svg>";
}
