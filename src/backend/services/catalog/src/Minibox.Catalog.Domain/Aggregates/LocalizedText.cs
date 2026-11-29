using Minibox.BuildingBlocks.Domain;

namespace Minibox.Catalog.Domain.Aggregates;

/// <summary>Đoạn văn bản ở một locale (hướng dẫn, cảnh báo, tuyên bố).</summary>
/// <param name="Locale">Mã BCP 47.</param>
/// <param name="Text">Nội dung.</param>
public sealed record LocalizedText(string Locale, string Text)
{
    /// <summary>Chuẩn hoá danh sách bản dịch: locale BCP 47 không lặp, nội dung trim 1..<paramref name="maxLength"/> ký tự, có <c>vi</c> nếu không rỗng.</summary>
    /// <param name="items">Đầu vào; <c>null</c> coi như rỗng.</param>
    /// <param name="maxLength">Độ dài tối đa của nội dung.</param>
    /// <returns>Danh sách đã trim; <c>null</c> nếu sai.</returns>
    public static LocalizedText[]? Clean(IReadOnlyCollection<LocalizedText>? items, int maxLength)
    {
        var clean = new List<LocalizedText>();
        foreach (var t in items ?? [])
        {
            if (t?.Locale is null || !TextRules.Locale().IsMatch(t.Locale) || string.IsNullOrWhiteSpace(t.Text)
                || t.Text.Trim().Length > maxLength || clean.Any(c => c.Locale == t.Locale))
                return null;
            clean.Add(t with { Text = t.Text.Trim() });
        }
        return clean.Count == 0 || clean.Any(c => c.Locale == LocaleChain.Default) ? clean.ToArray() : null;
    }
}
