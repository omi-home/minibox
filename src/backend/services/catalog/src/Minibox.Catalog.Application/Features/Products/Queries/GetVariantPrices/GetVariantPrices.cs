using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;

namespace Minibox.Catalog.Application.Features.Products.Queries.GetVariantPrices;

/// <summary>Truy vấn công khai giá hiện hành của nhiều biến thể (shop hiển thị, order/giỏ tính lại giá ở server).</summary>
/// <param name="VariantIds">Biến thể, 1..<see cref="MaxIds"/>.</param>
public sealed record GetVariantPrices(Guid[] VariantIds) : IQuery<VariantPriceView[]>
{
    /// <summary>Số biến thể tối đa mỗi lần hỏi.</summary>
    public const int MaxIds = 100;
}

/// <summary>Kiểm dữ liệu vào.</summary>
public sealed class GetVariantPricesValidator : AbstractValidator<GetVariantPrices>
{
    /// <summary>Khai báo luật: 1..<see cref="GetVariantPrices.MaxIds"/> biến thể.</summary>
    public GetVariantPricesValidator() =>
        RuleFor(x => x.VariantIds).NotEmpty().Must(ids => ids.Length <= GetVariantPrices.MaxIds).WithMessage($"Tối đa {GetVariantPrices.MaxIds} biến thể.");
}

/// <summary>Đọc qua <see cref="IProductReadService"/>.</summary>
/// <param name="reader">Port đọc.</param>
public sealed class GetVariantPricesHandler(IProductReadService reader) : IQueryHandler<GetVariantPrices, VariantPriceView[]>
{
    /// <inheritdoc/>
    /// <returns>Giá của biến thể đang hoạt động đã có giá; biến thể khác bị bỏ qua.</returns>
    public async ValueTask<Result<VariantPriceView[]>> Handle(GetVariantPrices query, CancellationToken cancellationToken) =>
        await reader.GetActivePricesAsync(query.VariantIds.Distinct().ToArray(), cancellationToken);
}
