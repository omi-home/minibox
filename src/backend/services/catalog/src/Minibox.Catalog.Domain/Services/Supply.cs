using Minibox.Catalog.Domain.Aggregates.Products;

namespace Minibox.Catalog.Domain.Services;

/// <summary>Mã nhãn hiển thị trên shop theo phương thức cung cấp và tồn khả dụng (chuỗi hiển thị dịch ở localization).</summary>
public static class SupplyLabels
{
    /// <summary>Có sẵn để giao từ tồn.</summary>
    public const string InStock = "in_stock";

    /// <summary>Cần in theo đơn.</summary>
    public const string MadeToOrder = "made_to_order";

    /// <summary>Hết hàng (chỉ bán từ tồn và tồn bằng 0).</summary>
    public const string OutOfStock = "out_of_stock";
}

/// <summary>Kết quả tách số lượng đặt theo tồn khả dụng.</summary>
/// <param name="FromStock">Phần lấy từ tồn có sẵn.</param>
/// <param name="ToMake">Phần cần in theo đơn.</param>
/// <param name="Unavailable">Phần không đáp ứng được (chỉ với <see cref="SupplyMethods.StockOnly"/> khi thiếu tồn).</param>
public sealed record SupplySplit(int FromStock, int ToMake, int Unavailable);

/// <summary>Domain service phương thức cung cấp (BRD BR-CAT-03): tách phần có sẵn/cần in và chọn nhãn hiển thị.</summary>
/// <remarks>Tồn khả dụng là ảnh chụp tại thời điểm tính (giỏ/báo giá); phần cần in phải được khách thấy và chấp thuận, không đổi âm thầm sau đặt hàng.</remarks>
public static class Supply
{
    /// <summary>Tách <paramref name="quantity"/> thành phần có sẵn, cần in và không đáp ứng được.</summary>
    /// <param name="method">Phương thức cung cấp (<see cref="SupplyMethods"/>).</param>
    /// <param name="quantity">Số lượng đặt, &gt; 0.</param>
    /// <param name="available">Tồn khả dụng hiện tại; âm coi như 0.</param>
    /// <returns>Phần tách; tổng ba phần bằng <paramref name="quantity"/>.</returns>
    /// <exception cref="ArgumentOutOfRangeException">Khi <paramref name="quantity"/> &lt;= 0.</exception>
    /// <exception cref="ArgumentException">Khi <paramref name="method"/> không hợp lệ.</exception>
    public static SupplySplit Split(string method, int quantity, int available)
    {
        ArgumentOutOfRangeException.ThrowIfNegativeOrZero(quantity);
        var fromStock = Math.Min(quantity, Math.Max(available, 0));
        return method switch
        {
            SupplyMethods.StockOnly => new SupplySplit(fromStock, 0, quantity - fromStock),
            SupplyMethods.MadeToOrder => new SupplySplit(0, quantity, 0),
            SupplyMethods.StockThenMake => new SupplySplit(fromStock, quantity - fromStock, 0),
            _ => throw new ArgumentException("Phương thức cung cấp không hợp lệ.", nameof(method)),
        };
    }

    /// <summary>Chọn nhãn hiển thị cho biến thể.</summary>
    /// <param name="method">Phương thức cung cấp (<see cref="SupplyMethods"/>).</param>
    /// <param name="available">Tồn khả dụng hiện tại.</param>
    /// <returns>Mã nhãn (<see cref="SupplyLabels"/>) theo thứ tự hiển thị.</returns>
    /// <exception cref="ArgumentException">Khi <paramref name="method"/> không hợp lệ.</exception>
    public static IReadOnlyList<string> Labels(string method, int available) => method switch
    {
        SupplyMethods.StockOnly => [available > 0 ? SupplyLabels.InStock : SupplyLabels.OutOfStock],
        SupplyMethods.MadeToOrder => [SupplyLabels.MadeToOrder],
        SupplyMethods.StockThenMake => available > 0 ? [SupplyLabels.InStock, SupplyLabels.MadeToOrder] : [SupplyLabels.MadeToOrder],
        _ => throw new ArgumentException("Phương thức cung cấp không hợp lệ.", nameof(method)),
    };
}
