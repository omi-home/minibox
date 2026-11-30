using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Products;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Slugs.Queries.ResolveSlugRedirect;

/// <summary>Truy vấn công khai slug hiện hành từ slug cũ để shop redirect 301.</summary>
/// <param name="Kind">Loại (<see cref="SlugKinds"/>).</param>
/// <param name="Slug">Slug cũ.</param>
/// <param name="Locale">Locale của request.</param>
public sealed record ResolveSlugRedirect(string Kind, string Slug, string Locale) : IQuery<LocaleSlug>;

/// <summary>Kiểm loại, slug và locale.</summary>
public sealed class ResolveSlugRedirectValidator : AbstractValidator<ResolveSlugRedirect>
{
    /// <summary>Khai báo luật: loại thuộc <see cref="SlugKinds"/>, slug 1..<see cref="Product.SlugMaxLength"/>, locale dạng BCP 47.</summary>
    public ResolveSlugRedirectValidator()
    {
        RuleFor(x => x.Kind).Must(SlugKinds.IsValid);
        RuleFor(x => x.Slug).NotEmpty().MaximumLength(Product.SlugMaxLength);
        RuleFor(x => x.Locale).NotEmpty().MaximumLength(35).Matches(@"^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*\z");
    }
}

/// <summary>Đọc slug hiện hành của đối tượng và chọn bản tốt nhất theo chuỗi fallback.</summary>
/// <param name="locales">Bản sao locale.</param>
/// <param name="reader">Port đọc.</param>
public sealed class ResolveSlugRedirectHandler(ILocaleReplica locales, ISlugRedirectReadService reader) : IQueryHandler<ResolveSlugRedirect, LocaleSlug>
{
    /// <inheritdoc/>
    /// <returns>Slug hiện hành; lỗi NotFound theo loại khi không có gì để redirect.</returns>
    public async ValueTask<Result<LocaleSlug>> Handle(ResolveSlugRedirect query, CancellationToken cancellationToken)
    {
        var chain = await locales.ChainAsync(query.Locale, cancellationToken);
        var current = await reader.CurrentSlugsAsync(query.Kind, query.Slug, chain, cancellationToken);
        if (LocaleChain.PickPerKey(current, _ => 0, s => s.Locale, chain).TryGetValue(0, out var best))
            return best;
        return query.Kind switch
        {
            SlugKinds.Product => ProductErrors.NotFound,
            SlugKinds.Category => CategoryErrors.NotFound,
            _ => TaxonErrors.NotFound,
        };
    }
}
