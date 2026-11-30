using Microsoft.Extensions.DependencyInjection;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Infrastructure.Localization;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Infrastructure.Integrations.Barcodes;
using Minibox.Catalog.Infrastructure.Messaging;
using Minibox.Catalog.Infrastructure.Persistence;

namespace Minibox.Catalog.Infrastructure;

/// <summary>Đăng ký Infrastructure của service catalog.</summary>
public static class InfrastructureSetup
{
    /// <summary>Đăng ký <see cref="CatalogDbContext"/> kèm Unit of Work, outbox Wolverine và kho Idempotency-Key
    /// (<see cref="PersistenceSetup.AddMiniboxPersistence{TDb}"/>), bản sao locale (<see cref="ILocaleReplica"/>), repository và read service cài port của Application, ánh xạ integration event, bộ vẽ mã vạch/QR.</summary>
    /// <param name="services">DI container; cần sẵn Wolverine (<c>UseMiniboxMessaging</c>), <see cref="ICurrentUser"/>, <see cref="TimeProvider"/>.</param>
    /// <param name="connectionString">Chuỗi kết nối role <c>catalog_app</c> (chỉ DML).</param>
    /// <returns><paramref name="services"/>.</returns>
    public static IServiceCollection AddCatalogInfrastructure(this IServiceCollection services, string connectionString) => services
        .AddMiniboxPersistence<CatalogDbContext>(connectionString)
        .AddLocaleReplica<CatalogDbContext>()
        .AddScoped<ICategoryRepository, CategoryRepository>()
        .AddScoped<ICategoryReadService, CategoryReadService>()
        .AddScoped<ITaxonRepository, TaxonRepository>()
        .AddScoped<ITaxonReadService, TaxonReadService>()
        .AddScoped<IProductTypeRepository, ProductTypeRepository>()
        .AddScoped<IProductTypeReadService, ProductTypeReadService>()
        .AddScoped<IProductRepository, ProductRepository>()
        .AddScoped<IProductReadService, ProductReadService>()
        .AddScoped<ISlugRedirectReadService, SlugRedirectReadService>()
        .AddScoped<IAvailableStock, AvailableStockReadModel>()
        .AddScoped<ISearchReadService, SearchReadService>()
        .AddScoped<IFileUploadRepository, FileUploadRepository>()
        .AddScoped<IFileUploadReadService, FileUploadReadService>()
        .AddScoped<IProductSafetyReadService, ProductSafetyReadService>()
        .AddScoped<IDigitalFileRepository, DigitalFileRepository>()
        .AddScoped<IDigitalFileReadService, DigitalFileReadService>()
        .AddScoped<IProductGalleryRepository, ProductGalleryRepository>()
        .AddScoped<IProductMediaReadService, ProductMediaReadService>()
        .AddScoped<IProductRevisionRepository, ProductRevisionRepository>()
        .AddScoped<IProductRevisionReadService, ProductRevisionReadService>()
        .AddSingleton<IIntegrationEventMapper, CatalogIntegrationEvents>()
        .AddSingleton<IBarcodeRenderer, SvgBarcodeRenderer>();
}
