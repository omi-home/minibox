using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;

namespace Minibox.Catalog.Application.Features.Search.Queries.SearchCatalog;

/// <summary>Tìm sản phẩm công khai theo SKU/tên, có bộ lọc, sắp xếp và facet.</summary>
/// <param name="Criteria">Điều kiện tìm.</param>
public sealed record SearchCatalog(SearchCriteria Criteria) : IQuery<SearchResult>
{
    /// <summary>Giới hạn kết quả.</summary>
    public const int MaxLimit = 50;
}

/// <summary>Kiểm dữ liệu vào.</summary>
public sealed class SearchCatalogValidator : AbstractValidator<SearchCatalog>
{
    /// <summary>Khai báo luật: cần cụm tìm hoặc danh mục; giá không âm và min ≤ max; thuộc tính đủ cặp; sắp xếp hợp lệ.</summary>
    public SearchCatalogValidator()
    {
        RuleFor(x => x.Criteria.Text).NotNull().MaximumLength(100);
        RuleFor(x => x.Criteria).Must(c => c.Text.Trim().Length > 0 || c.CategoryId is not null).WithMessage("Cần cụm tìm hoặc danh mục.");
        RuleFor(x => x.Criteria.Locale).NotEmpty().MaximumLength(16);
        RuleFor(x => x.Criteria.Limit).InclusiveBetween(1, SearchCatalog.MaxLimit);
        RuleFor(x => x.Criteria.MinPrice).GreaterThanOrEqualTo(0).When(x => x.Criteria.MinPrice is not null);
        RuleFor(x => x.Criteria).Must(c => c.MinPrice is null || c.MaxPrice is null || c.MinPrice <= c.MaxPrice).WithMessage("Giá tối thiểu phải ≤ giá tối đa.");
        RuleFor(x => x.Criteria).Must(c => (c.AttributeId is null) == string.IsNullOrEmpty(c.AttributeValue)).WithMessage("Thuộc tính cần cả mã và giá trị.");
        RuleFor(x => x.Criteria.AttributeValue).MaximumLength(2000);
        RuleFor(x => x.Criteria.Sort).Must(s => SearchSorts.All.Contains(s)).WithMessage($"Sắp xếp: {string.Join(", ", SearchSorts.All)}.");
    }
}

/// <summary>Đọc qua <see cref="ISearchReadService"/>.</summary>
/// <param name="search">Port tìm kiếm.</param>
public sealed class SearchCatalogHandler(ISearchReadService search) : IQueryHandler<SearchCatalog, SearchResult>
{
    /// <inheritdoc/>
    public async ValueTask<Result<SearchResult>> Handle(SearchCatalog query, CancellationToken cancellationToken) =>
        await search.SearchAsync(query.Criteria with { Text = query.Criteria.Text.Trim() }, cancellationToken);
}
