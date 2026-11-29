using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates;
using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.ProductTypes.Commands.SetProductTypeSafety;

/// <summary>Lệnh đặt hồ sơ an toàn của nhóm (cờ bắt buộc thông tin an toàn + cảnh báo chung); cần quyền <see cref="CatalogPermissions.AttributeManage"/>.</summary>
/// <param name="Id">Nhóm.</param>
/// <param name="RequiresSafetyInfo">Sản phẩm thuộc nhóm bắt buộc thông tin sử dụng/an toàn trước khi gửi duyệt.</param>
/// <param name="Warnings">Cảnh báo theo locale (thay hết bộ cũ), có <c>vi</c> nếu không rỗng.</param>
/// <param name="Version">Phiên bản lúc tải.</param>
public sealed record SetProductTypeSafety(Guid Id, bool RequiresSafetyInfo, LocalizedTextDto[] Warnings, long Version) : ICommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.AttributeManage;
}

/// <summary>Đặt qua <see cref="ProductType.SetSafety"/>.</summary>
/// <param name="types">Repository nhóm sản phẩm.</param>
public sealed class SetProductTypeSafetyHandler(IProductTypeRepository types) : ICommandHandler<SetProductTypeSafety>
{
    /// <inheritdoc/>
    /// <returns>Thành công; lỗi <see cref="ProductTypeErrors.NotFound"/>, lỗi của <see cref="ProductType.SetSafety"/> hoặc xung đột phiên bản.</returns>
    public async ValueTask<Result> Handle(SetProductTypeSafety command, CancellationToken cancellationToken)
    {
        if (await types.GetAsync(command.Id, cancellationToken) is not { } type)
            return ProductTypeErrors.NotFound;
        var set = type.SetSafety(command.RequiresSafetyInfo, ToDomain(command.Warnings));
        return set.IsFailure ? set : await types.UpdateAsync(type, command.Version, cancellationToken);
    }

    /// <summary>Chuyển bản dịch sang đầu vào của aggregate.</summary>
    /// <param name="items">Bản dịch nhận từ client; <c>null</c> coi như rỗng.</param>
    /// <returns>Bản dịch cho Domain.</returns>
    internal static LocalizedText[] ToDomain(IEnumerable<LocalizedTextDto>? items) =>
        items?.Select(t => t is null ? null! : new LocalizedText(t.Locale, t.Text)).ToArray() ?? [];
}
