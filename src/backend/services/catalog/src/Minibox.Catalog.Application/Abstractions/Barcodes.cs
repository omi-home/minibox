namespace Minibox.Catalog.Application.Abstractions;

/// <summary>Loại mã in được từ SKU (giá trị tham số <c>kind</c>).</summary>
public static class BarcodeKinds
{
    /// <summary>Mã vạch 1D Code 128 (tập B).</summary>
    public const string Code128 = "code128";

    /// <summary>Mã QR (mức sửa lỗi M).</summary>
    public const string Qr = "qr";

    /// <summary>Mọi loại hợp lệ.</summary>
    public static readonly IReadOnlyList<string> All = [Code128, Qr];
}

/// <summary>Port vẽ mã vạch/QR ra SVG (adapter ở Infrastructure).</summary>
public interface IBarcodeRenderer
{
    /// <summary>Vẽ <paramref name="text"/> thành SVG.</summary>
    /// <param name="kind">Loại mã (<see cref="BarcodeKinds"/>).</param>
    /// <param name="text">Nội dung ASCII in được (SKU).</param>
    /// <returns>Tài liệu SVG; mỗi module là đơn vị 1 của <c>viewBox</c>, có vùng trống quanh mã.</returns>
    /// <exception cref="ArgumentException">Khi <paramref name="kind"/> không hợp lệ hoặc <paramref name="text"/> có ký tự ngoài ASCII in được.</exception>
    string Svg(string kind, string text);
}
