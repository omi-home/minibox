using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Errors;
using Minibox.Catalog.Domain.Services;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetVariantSupply;

/// <summary>Tình trạng cung cấp của biến thể cho shop/giỏ: nhãn hiển thị và phần có sẵn/cần in của số lượng đặt.</summary>
/// <param name="SupplyMethod">Phương thức cung cấp.</param>
/// <param name="Available">Tồn khả dụng lúc đọc.</param>
/// <param name="FromStock">Phần lấy từ tồn.</param>
/// <param name="ToMake">Phần cần in.</param>
/// <param name="Unavailable">Phần không đáp ứng được (chỉ bán từ tồn khi thiếu).</param>
/// <param name="Labels">Mã nhãn: <c>in_stock</c>, <c>made_to_order</c>, <c>out_of_stock</c>.</param>
public sealed record VariantSupplyView(string SupplyMethod, int Available, int FromStock, int ToMake, int Unavailable, IReadOnlyList<string> Labels);

/// <summary>Truy vấn công khai tình trạng cung cấp của biến thể đang hoạt động (không cần đăng nhập).</summary>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Quantity">Số lượng muốn đặt, 1..<see cref="MaxQuantity"/>.</param>
public sealed record GetVariantSupply(Guid VariantId, int Quantity) : IQuery<VariantSupplyView>
{
    /// <summary>Số lượng tối đa mỗi lần hỏi.</summary>
    public const int MaxQuantity = 10_000;
}

/// <summary>Kiểm dữ liệu vào.</summary>
public sealed class GetVariantSupplyValidator : AbstractValidator<GetVariantSupply>
{
    /// <summary>Khai báo luật: số lượng 1..<see cref="GetVariantSupply.MaxQuantity"/>.</summary>
    public GetVariantSupplyValidator() => RuleFor(x => x.Quantity).InclusiveBetween(1, GetVariantSupply.MaxQuantity);
}

/// <summary>Đọc phương thức + tồn khả dụng rồi tính bằng <see cref="Supply"/>.</summary>
/// <param name="reader">Port đọc sản phẩm.</param>
/// <param name="stock">Cổng tồn khả dụng.</param>
public sealed class GetVariantSupplyHandler(IProductReadService reader, IAvailableStock stock) : IQueryHandler<GetVariantSupply, VariantSupplyView>
{
    /// <inheritdoc/>
    /// <returns>Tình trạng; lỗi <see cref="ProductErrors.VariantNotFound"/> nếu không có hoặc đã vô hiệu.</returns>
    public async ValueTask<Result<VariantSupplyView>> Handle(GetVariantSupply query, CancellationToken cancellationToken)
    {
        if (await reader.GetActiveSupplyMethodAsync(query.VariantId, cancellationToken) is not { } method)
            return ProductErrors.VariantNotFound;
        var available = await stock.GetAsync(query.VariantId, cancellationToken);
        var split = Supply.Split(method, query.Quantity, available);
        return new VariantSupplyView(method, available, split.FromStock, split.ToMake, split.Unavailable, Supply.Labels(method, available));
    }
}
