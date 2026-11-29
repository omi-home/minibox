using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Domain.Aggregates.ProductTypes;

/// <summary>Cảnh báo an toàn của nhóm ở một locale (điện, linh kiện, chi tiết nhỏ, giới hạn nhiệt…), hiện trên trang mọi sản phẩm thuộc nhóm.</summary>
public sealed class ProductTypeWarning
{
    internal ProductTypeWarning(string locale, string text) => (Locale, Text) = (locale, text);

    /// <summary>Mã BCP 47.</summary>
    public string Locale { get; private set; }

    /// <summary>Nội dung cảnh báo.</summary>
    public string Text { get; internal set; }
}

/// <summary>Đã đổi hồ sơ an toàn của nhóm.</summary>
/// <param name="ProductTypeId">Nhóm.</param>
/// <param name="RequiresSafetyInfo">Sản phẩm thuộc nhóm bắt buộc có thông tin sử dụng/an toàn trước khi gửi duyệt.</param>
/// <param name="Warnings">Cảnh báo theo locale.</param>
public sealed record ProductTypeSafetyChanged(Guid ProductTypeId, bool RequiresSafetyInfo, LocalizedText[] Warnings) : IDomainEvent;

public sealed partial class ProductType
{
    /// <summary>Độ dài tối đa của một cảnh báo.</summary>
    public const int WarningMaxLength = 2000;

    readonly List<ProductTypeWarning> _warnings = [];

    /// <summary>Sản phẩm thuộc nhóm bắt buộc có thông tin sử dụng/an toàn trước khi gửi duyệt (BRD §4.3).</summary>
    public bool RequiresSafetyInfo { get; private set; }

    /// <summary>Cảnh báo theo locale; rỗng = nhóm không có cảnh báo chung.</summary>
    public IReadOnlyList<ProductTypeWarning> Warnings => _warnings;

    /// <summary>Đặt cờ bắt buộc thông tin an toàn và cảnh báo chung của nhóm (thay hết bộ cũ). Phát <see cref="ProductTypeSafetyChanged"/>.</summary>
    /// <param name="requiresSafetyInfo">Bắt buộc thông tin sử dụng/an toàn.</param>
    /// <param name="warnings">Cảnh báo theo locale, có <c>vi</c> nếu không rỗng, mỗi bản 1..<see cref="WarningMaxLength"/> ký tự.</param>
    /// <returns>Thành công; lỗi <see cref="ProductTypeErrors.Archived"/> hoặc <see cref="ProductTypeErrors.WarningInvalid"/>; lỗi thì không đổi gì.</returns>
    public Result SetSafety(bool requiresSafetyInfo, IReadOnlyCollection<LocalizedText> warnings)
    {
        if (IsArchived)
            return ProductTypeErrors.Archived;
        var clean = LocalizedText.Clean(warnings, WarningMaxLength);
        if (clean is null)
            return ProductTypeErrors.WarningInvalid;
        RequiresSafetyInfo = requiresSafetyInfo;
        _warnings.RemoveAll(w => clean.All(c => c.Locale != w.Locale));
        foreach (var c in clean)
        {
            if (_warnings.FirstOrDefault(w => w.Locale == c.Locale) is { } existing)
                existing.Text = c.Text;
            else
                _warnings.Add(new ProductTypeWarning(c.Locale, c.Text));
        }
        Raise(new ProductTypeSafetyChanged(Id, requiresSafetyInfo, clean));
        return Result.Success();
    }
}
