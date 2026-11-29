using FluentValidation;
using Microsoft.Extensions.DependencyInjection;
using Minibox.BuildingBlocks.Application.Storage;
using Minibox.Catalog.Application.Features.Uploads.Commands.InspectFileUpload;

namespace Minibox.Catalog.Application;

/// <summary>Đăng ký Application của service catalog (handler do <c>AddMediator</c> ở Api sinh mã đăng ký).</summary>
public static class ApplicationSetup
{
    /// <summary>Đăng ký mọi <see cref="IValidator{T}"/> trong assembly (singleton, không trạng thái) cho <c>ValidationBehavior</c>,
    /// và lệnh kiểm upload (<see cref="UploadInspectionCommand"/> dựng <see cref="InspectFileUpload"/>).</summary>
    /// <param name="services">DI container.</param>
    /// <returns><paramref name="services"/>.</returns>
    public static IServiceCollection AddCatalogApplication(this IServiceCollection services)
    {
        var validators = typeof(ApplicationSetup).Assembly.GetTypes()
            .Where(t => t is { IsClass: true, IsAbstract: false })
            .SelectMany(t => t.GetInterfaces().Where(i => i.IsGenericType && i.GetGenericTypeDefinition() == typeof(IValidator<>)), (t, i) => (t, i));
        foreach (var (type, contract) in validators)
            services.AddSingleton(contract, type);
        services.AddScoped<Features.Products.PublishChecks>().AddScoped<Features.Products.RevisionStaging>();
        return services.AddSingleton(new UploadInspectionCommand(id => new InspectFileUpload(id)));
    }
}
