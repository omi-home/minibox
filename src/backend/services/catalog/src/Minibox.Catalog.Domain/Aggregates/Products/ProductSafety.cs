using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Domain.Aggregates.Products;

/// <summary>Loại tuyên bố an toàn cần căn cứ (giá trị cột <c>product_safety_claim.kind</c>).</summary>
public static class SafetyClaimKinds
{
    /// <summary>An toàn cho thủy sinh (bể cá, cây thủy sinh).</summary>
    public const string AquaticSafety = "aquatic_safety";

    /// <summary>Tính chất vật liệu (chịu nhiệt, tiếp xúc thực phẩm, chống UV…).</summary>
    public const string Material = "material";

    /// <summary>Mọi loại hợp lệ.</summary>
    public static readonly IReadOnlyList<string> All = [AquaticSafety, Material];
}

/// <summary>Tuyên bố an toàn đầu vào.</summary>
/// <param name="Kind">Loại (<see cref="SafetyClaimKinds"/>).</param>
/// <param name="EvidenceUploadId">Upload tệp căn cứ (bucket <c>catalog-evidence</c>, đã đạt kiểm); bắt buộc.</param>
/// <param name="Statements">Nội dung tuyên bố theo locale, có <c>vi</c>.</param>
public sealed record SafetyClaimInput(string Kind, Guid EvidenceUploadId, IReadOnlyCollection<LocalizedText> Statements);

/// <summary>Thông tin sử dụng/an toàn của sản phẩm ở một locale (hướng dẫn, điều kiện, giới hạn nhiệt, chăm sóc).</summary>
public sealed class ProductUsageText
{
    internal ProductUsageText(string locale, string text) => (Locale, Text) = (locale, text);

    /// <summary>Mã BCP 47.</summary>
    public string Locale { get; private set; }

    /// <summary>Nội dung.</summary>
    public string Text { get; internal set; }
}

/// <summary>Tuyên bố an toàn đã lưu, luôn gắn tệp căn cứ.</summary>
public sealed class ProductSafetyClaim
{
    readonly List<ProductSafetyClaimText> _statements = [];

    ProductSafetyClaim(Guid id) => Id = id;

    internal ProductSafetyClaim(Guid id, int sortOrder, SafetyClaimInput input) : this(id)
    {
        (SortOrder, Kind, EvidenceUploadId) = (sortOrder, input.Kind, input.EvidenceUploadId);
        _statements.AddRange(input.Statements.Select(s => new ProductSafetyClaimText(s.Locale, s.Text)));
    }

    /// <summary>Id (UUIDv7).</summary>
    public Guid Id { get; private set; }

    /// <summary>Thứ tự hiển thị.</summary>
    public int SortOrder { get; private set; }

    /// <summary>Loại (<see cref="SafetyClaimKinds"/>).</summary>
    public string Kind { get; private set; } = "";

    /// <summary>Upload tệp căn cứ.</summary>
    public Guid EvidenceUploadId { get; private set; }

    /// <summary>Nội dung theo locale.</summary>
    public IReadOnlyList<ProductSafetyClaimText> Statements => _statements;
}

/// <summary>Nội dung tuyên bố ở một locale.</summary>
public sealed class ProductSafetyClaimText
{
    internal ProductSafetyClaimText(string locale, string statement) => (Locale, Statement) = (locale, statement);

    /// <summary>Mã BCP 47.</summary>
    public string Locale { get; private set; }

    /// <summary>Nội dung.</summary>
    public string Statement { get; private set; }
}

/// <summary>Đã đổi thông tin sử dụng/an toàn và tuyên bố của sản phẩm.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="Usage">Thông tin sử dụng theo locale.</param>
/// <param name="Claims">Tuyên bố (kèm upload căn cứ).</param>
public sealed record ProductSafetyChanged(Guid ProductId, LocalizedText[] Usage, SafetyClaimInput[] Claims) : IDomainEvent;

public sealed partial class Product
{
    /// <summary>Độ dài tối đa của thông tin sử dụng ở một locale.</summary>
    public const int UsageMaxLength = 10000;

    /// <summary>Độ dài tối đa của một tuyên bố ở một locale.</summary>
    public const int ClaimMaxLength = 1000;

    /// <summary>Số tuyên bố tối đa.</summary>
    public const int MaxClaims = 20;

    readonly List<ProductUsageText> _usage = [];
    readonly List<ProductSafetyClaim> _claims = [];

    /// <summary>Thông tin sử dụng/an toàn theo locale.</summary>
    public IReadOnlyList<ProductUsageText> Usage => _usage;

    /// <summary>Tuyên bố an toàn theo thứ tự hiển thị.</summary>
    public IReadOnlyList<ProductSafetyClaim> SafetyClaims => _claims;

    /// <summary>Đặt thông tin sử dụng và tuyên bố an toàn (thay hết bộ cũ). Phát <see cref="ProductSafetyChanged"/>.</summary>
    /// <param name="usage">Thông tin sử dụng theo locale, có <c>vi</c> nếu không rỗng, mỗi bản 1..<see cref="UsageMaxLength"/> ký tự.</param>
    /// <param name="claims">Tuyên bố, tối đa <see cref="MaxClaims"/>; mỗi tuyên bố có loại hợp lệ, tệp căn cứ và nội dung có <c>vi</c>.</param>
    /// <param name="now">Thời điểm (sinh Id tuyên bố).</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.UsageInvalid"/>, <see cref="ProductErrors.ClaimInvalid"/> hoặc
    /// <see cref="ProductErrors.ClaimEvidenceMissing"/>; lỗi thì không đổi gì.</returns>
    /// <remarks>Chỉ kiểm có Id tệp căn cứ; việc upload tồn tại, đúng bucket và đã đạt kiểm do lệnh ứng dụng kiểm trước.</remarks>
    public Result SetSafety(IReadOnlyCollection<LocalizedText> usage, IReadOnlyCollection<SafetyClaimInput> claims, DateTimeOffset now)
    {
        var valid = ValidateSafety(usage, claims);
        if (valid.IsFailure)
            return valid.Error;
        var (cleanUsage, cleanClaims) = valid.Value;
        _usage.RemoveAll(u => cleanUsage.All(c => c.Locale != u.Locale));
        foreach (var c in cleanUsage)
        {
            if (_usage.FirstOrDefault(u => u.Locale == c.Locale) is { } existing)
                existing.Text = c.Text;
            else
                _usage.Add(new ProductUsageText(c.Locale, c.Text));
        }
        _claims.Clear();
        _claims.AddRange(cleanClaims.Select((c, i) => new ProductSafetyClaim(Guid.CreateVersion7(now), i, c)));
        Raise(new ProductSafetyChanged(Id, cleanUsage, [.. cleanClaims]));
        return Result.Success();
    }

    /// <summary>Kiểm và chuẩn hoá thông tin sử dụng/tuyên bố (không đổi trạng thái); dùng chung cho <see cref="SetSafety"/> và bản sửa chờ duyệt.</summary>
    /// <param name="usage">Thông tin sử dụng theo locale.</param>
    /// <param name="claims">Tuyên bố.</param>
    /// <returns>Cặp đã chuẩn hoá; lỗi <see cref="ProductErrors.UsageInvalid"/>, <see cref="ProductErrors.ClaimInvalid"/> hoặc <see cref="ProductErrors.ClaimEvidenceMissing"/>.</returns>
    public static Result<(LocalizedText[] Usage, SafetyClaimInput[] Claims)> ValidateSafety(IReadOnlyCollection<LocalizedText> usage, IReadOnlyCollection<SafetyClaimInput> claims)
    {
        var cleanUsage = LocalizedText.Clean(usage, UsageMaxLength);
        if (cleanUsage is null)
            return ProductErrors.UsageInvalid;
        var cleanClaims = new List<SafetyClaimInput>();
        foreach (var c in claims ?? [])
        {
            if (c is null || !SafetyClaimKinds.All.Contains(c.Kind) || cleanClaims.Count == MaxClaims)
                return ProductErrors.ClaimInvalid;
            if (c.EvidenceUploadId == Guid.Empty)
                return ProductErrors.ClaimEvidenceMissing;
            var statements = LocalizedText.Clean(c.Statements, ClaimMaxLength);
            if (statements is not { Length: > 0 })
                return ProductErrors.ClaimInvalid;
            cleanClaims.Add(c with { Statements = statements });
        }
        return (cleanUsage, cleanClaims.ToArray());
    }

    /// <summary>Kiểm sản phẩm thiếu thông tin an toàn mà nhóm bắt buộc.</summary>
    /// <param name="type">Nhóm của sản phẩm.</param>
    /// <returns><c>true</c> nếu nhóm bắt buộc mà sản phẩm chưa có thông tin sử dụng/an toàn.</returns>
    public bool MissingSafetyInfo(ProductType type) => type.RequiresSafetyInfo && _usage.Count == 0;
}
