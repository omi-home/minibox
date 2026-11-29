using Mediator;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Search.Queries.SearchCatalog;

namespace Minibox.Catalog.Api.Endpoints.Search;

/// <summary>Endpoint tìm kiếm công khai.</summary>
public static class SearchEndpoints
{
    /// <summary>Map công khai <c>GET /search?q=&amp;locale=vi&amp;limit=20&amp;categoryId=&amp;minPrice=&amp;maxPrice=&amp;attributeId=&amp;attributeValue=&amp;inStock=&amp;needsPrint=&amp;hasFile=&amp;sort=</c>
    /// (<c>sort</c>: <see cref="SearchSorts"/>); trả kết quả và facet.</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapSearchEndpoints(this IEndpointRouteBuilder endpoints)
    {
        endpoints.MapGet("/search", async (string? q, string? locale, int? limit, Guid? categoryId, long? minPrice, long? maxPrice, Guid? attributeId,
                string? attributeValue, bool? inStock, bool? needsPrint, bool? hasFile, string? sort, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SearchCatalog(new SearchCriteria(q ?? "", locale ?? "vi", limit ?? 20, categoryId, minPrice, maxPrice, attributeId,
                    attributeValue, inStock, needsPrint, hasFile, sort ?? SearchSorts.Relevance)), ct)).ToHttpResult())
            .WithTags("Search").Produces<SearchResult>();
        return endpoints;
    }
}
