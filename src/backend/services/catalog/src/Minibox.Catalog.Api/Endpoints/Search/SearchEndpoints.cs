using Mediator;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Search.Queries.SearchCatalog;

namespace Minibox.Catalog.Api.Endpoints.Search;

/// <summary>Endpoint tìm kiếm công khai.</summary>
public static class SearchEndpoints
{
    /// <summary>Map công khai <c>GET /search?q=…&amp;locale=vi&amp;limit=20</c>.</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapSearchEndpoints(this IEndpointRouteBuilder endpoints)
    {
        endpoints.MapGet("/search", async (string? q, string? locale, int? limit, ISender sender, CancellationToken ct) =>
                (await sender.Send(new SearchCatalog(q ?? "", locale ?? "vi", limit ?? 20), ct)).ToHttpResult())
            .WithTags("Search").Produces<SearchHit[]>();
        return endpoints;
    }
}
