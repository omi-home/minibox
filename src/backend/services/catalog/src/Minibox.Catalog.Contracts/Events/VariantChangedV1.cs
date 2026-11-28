namespace Minibox.Catalog.Contracts.Events;

/// <summary>Integration event <c>catalog.VariantChanged.v1</c>: biến thể vừa được tạo, sửa dữ liệu riêng hoặc vô hiệu/kích hoạt lại;
/// mang trạng thái đầy đủ để service khác (kho, giỏ, đơn, vận chuyển) giữ bản sao theo <paramref name="VariantId"/>.</summary>
/// <param name="VariantId">Id biến thể (UUIDv7).</param>
/// <param name="ProductId">Sản phẩm chứa biến thể.</param>
/// <param name="Sku">SKU duy nhất toàn hệ thống, chữ hoa, không đổi sau khi tạo.</param>
/// <param name="TrackingMode">Chế độ theo dõi tồn: <c>sku</c>, <c>lot</c> hoặc <c>serial</c>.</param>
/// <param name="Active"><c>false</c> = đã vô hiệu: không thêm vào giỏ, không hiện để chọn trên shop.</param>
/// <param name="WeightGrams">Khối lượng (gram); <c>null</c> = chưa có.</param>
/// <param name="LengthMm">Dài (mm); <c>null</c> = chưa có.</param>
/// <param name="WidthMm">Rộng (mm); <c>null</c> = chưa có.</param>
/// <param name="HeightMm">Cao (mm); <c>null</c> = chưa có.</param>
/// <remarks>Hợp đồng là <c>contracts/events/catalog.VariantChanged.v1.json</c>; đổi phá vỡ thì tạo <c>V2</c>, không sửa V1.
/// Ghi đè bản sao theo <paramref name="VariantId"/>; nhãn tổ hợp và ảnh đọc qua API catalog.</remarks>
public sealed record VariantChangedV1(Guid VariantId, Guid ProductId, string Sku, string TrackingMode, bool Active,
    int? WeightGrams, int? LengthMm, int? WidthMm, int? HeightMm);
