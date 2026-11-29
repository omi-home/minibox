using Mediator;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Search.Queries.SearchCatalog;

namespace Minibox.Catalog.Api.Endpoints.Search;

/// <summary>Endpoint tìm kiếm công khai.</summary>
public static class SearchEndpoints
{
    /// <summary>Map công khai <c>GET /search?q=&amp;locale=vi&amp;limit=20&amp;categoryId=&amp;minPrice=&amp;maxPrice=&amp;attributeId=&amp;attributeValue=&amp;inStock=&amp;needsPrint=&amp;hasFile=&amp;sort=</c>
    /// (<c>sort</c>: <see cref="SearchSorts"/>) trả danh sách kết quả, và <c>GET /search/facets</c> cùng tham số trả facet đếm trên tập đã lọc
    /// (tách đường để giữ nguyên hợp đồng <c>/search</c> là mảng).</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapSearchEndpoints(this IEndpointRouteBuilder endpoints)
    {
        static SearchCatalog Query(string? q, string? locale, int? limit, Guid? categoryId, long? minPrice, long? maxPrice, Guid? attributeId,
            string? attributeValue, bool? inStock, bool? needsPrint, bool? hasFile, string? sort) =>
            new(new SearchCriteria(q ?? "", locale ?? "vi", limit ?? 20, categoryId, minPrice, maxPrice, attributeId, attributeValue, inStock, needsPrint,
                hasFile, sort ?? SearchSorts.Relevance));

        endpoints.MapGet("/search", async (string? q, string? locale, int? limit, Guid? categoryId, long? minPrice, long? maxPrice, Guid? attributeId,
                string? attributeValue, bool? inStock, bool? needsPrint, bool? hasFile, string? sort, ISender sender, CancellationToken ct) =>
                (await sender.Send(Query(q, locale, limit, categoryId, minPrice, maxPrice, attributeId, attributeValue, inStock, needsPrint, hasFile, sort), ct))
                .ToHttpResult(r => Results.Ok(r.Hits)))
            .WithTags("Search").Produces<SearchHit[]>();
        endpoints.MapGet("/search/facets", async (string? q, string? locale, int? limit, Guid? categoryId, long? minPrice, long? maxPrice, Guid? attributeId,
                string? attributeValue, bool? inStock, bool? needsPrint, bool? hasFile, string? sort, ISender sender, CancellationToken ct) =>
                (await sender.Send(Query(q, locale, limit, categoryId, minPrice, maxPrice, attributeId, attributeValue, inStock, needsPrint, hasFile, sort), ct))
                .ToHttpResult(r => Results.Ok(r.Facets)))
            .WithTags("Search").Produces<SearchFacets>();
        return endpoints;
    }
}
