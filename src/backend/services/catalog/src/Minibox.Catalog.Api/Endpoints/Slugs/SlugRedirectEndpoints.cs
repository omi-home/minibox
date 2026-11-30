using Mediator;
using Minibox.BuildingBlocks.Web;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Application.Features.Slugs.Queries.ResolveSlugRedirect;

namespace Minibox.Catalog.Api.Endpoints.Slugs;

/// <summary>Endpoint công khai tra slug cũ → slug hiện hành.</summary>
public static class SlugRedirectEndpoints
{
    /// <summary>Map công khai <c>GET /slug-redirects/{kind}/{slug}?locale=</c> (<c>kind</c>: <see cref="SlugKinds"/>) trả slug hiện hành để shop redirect 301.</summary>
    /// <param name="endpoints">Bộ định tuyến.</param>
    /// <returns><paramref name="endpoints"/> để gọi tiếp.</returns>
    public static IEndpointRouteBuilder MapSlugRedirectEndpoints(this IEndpointRouteBuilder endpoints)
    {
        endpoints.MapGet("/slug-redirects/{kind}/{slug}", async (string kind, string slug, string? locale, ISender sender, CancellationToken ct) =>
                (await sender.Send(new ResolveSlugRedirect(kind, slug, locale ?? "vi"), ct)).ToHttpResult())
            .WithTags("Slugs").Produces<LocaleSlug>();
        return endpoints;
    }
}
