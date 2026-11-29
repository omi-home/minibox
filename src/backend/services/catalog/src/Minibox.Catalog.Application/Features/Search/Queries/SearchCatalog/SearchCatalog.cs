using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;

namespace Minibox.Catalog.Application.Features.Search.Queries.SearchCatalog;

/// <summary>Tìm sản phẩm công khai theo SKU hoặc tên.</summary>
/// <param name="Text">Cụm tìm.</param>
/// <param name="Locale">Ngôn ngữ tên.</param>
/// <param name="Limit">Số kết quả tối đa (1..<see cref="MaxLimit"/>).</param>
public sealed record SearchCatalog(string Text, string Locale = "vi", int Limit = 20) : IQuery<SearchHit[]>
{
    /// <summary>Giới hạn kết quả.</summary>
    public const int MaxLimit = 50;
}

/// <summary>Kiểm dữ liệu vào.</summary>
public sealed class SearchCatalogValidator : AbstractValidator<SearchCatalog>
{
    /// <summary>Khai báo luật.</summary>
    public SearchCatalogValidator()
    {
        RuleFor(x => x.Text).NotEmpty().MaximumLength(100);
        RuleFor(x => x.Locale).NotEmpty().MaximumLength(16);
        RuleFor(x => x.Limit).InclusiveBetween(1, SearchCatalog.MaxLimit);
    }
}

/// <summary>Đọc qua <see cref="ISearchReadService"/>.</summary>
/// <param name="search">Port tìm kiếm.</param>
public sealed class SearchCatalogHandler(ISearchReadService search) : IQueryHandler<SearchCatalog, SearchHit[]>
{
    /// <inheritdoc/>
    public async ValueTask<Result<SearchHit[]>> Handle(SearchCatalog query, CancellationToken cancellationToken) =>
        await search.SearchAsync(query.Text.Trim(), query.Locale, query.Limit, cancellationToken);
}
