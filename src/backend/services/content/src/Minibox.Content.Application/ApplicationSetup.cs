using FluentValidation;
using Microsoft.Extensions.DependencyInjection;
using Minibox.BuildingBlocks.Application.Storage;
using Minibox.Content.Application.Features.Media.Commands.ProcessMediaImage;

namespace Minibox.Content.Application;

/// <summary>Đăng ký Application của service content (handler do <c>AddMediator</c> ở Api sinh mã đăng ký).</summary>
public static class ApplicationSetup
{
    /// <summary>Đăng ký mọi <see cref="IValidator{T}"/> trong assembly (singleton, không trạng thái) cho <c>ValidationBehavior</c>,
    /// và lệnh kiểm upload (<see cref="UploadInspectionCommand"/> dựng <see cref="ProcessMediaImage"/>).</summary>
    /// <param name="services">DI container.</param>
    /// <returns><paramref name="services"/>.</returns>
    public static IServiceCollection AddContentApplication(this IServiceCollection services)
    {
        var validators = typeof(ApplicationSetup).Assembly.GetTypes()
            .Where(t => t is { IsClass: true, IsAbstract: false })
            .SelectMany(t => t.GetInterfaces().Where(i => i.IsGenericType && i.GetGenericTypeDefinition() == typeof(IValidator<>)), (t, i) => (t, i));
        foreach (var (type, contract) in validators)
            services.AddSingleton(contract, type);
        return services.AddSingleton(new UploadInspectionCommand(id => new ProcessMediaImage(id)));
    }
}
