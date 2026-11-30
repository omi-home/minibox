using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.DependencyInjection;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Infrastructure.Persistence;
using Minibox.Identity.Application.Abstractions;
using Minibox.Identity.Infrastructure.Integrations.Email;
using Minibox.Identity.Infrastructure.Integrations.Social;
using Minibox.Identity.Infrastructure.Messaging;
using Minibox.Identity.Infrastructure.Persistence;
using Minibox.Identity.Infrastructure.Security;

namespace Minibox.Identity.Infrastructure;

/// <summary>Đăng ký Infrastructure của service identity.</summary>
public static class InfrastructureSetup
{
    /// <summary>Đăng ký <see cref="IdentityDbContext"/> kèm Unit of Work, outbox, kho Idempotency-Key; repository, read service và
    /// adapter (băm mật khẩu, mã hoá MFA, key ring, ký JWT) cài port của Application.</summary>
    /// <param name="services">DI container; cần sẵn Wolverine (<c>UseMiniboxMessaging</c>), <see cref="ICurrentUser"/>, <see cref="TimeProvider"/>,
    /// <see cref="IConfiguration"/> có <c>Mfa:EncryptionKey</c> (base64 32 byte) và <c>Jwt:Issuer</c> (đọc lúc dùng lần đầu).</param>
    /// <param name="connectionString">Chuỗi kết nối role <c>identity_app</c> (chỉ DML).</param>
    /// <returns><paramref name="services"/>.</returns>
    public static IServiceCollection AddIdentityInfrastructure(this IServiceCollection services, string connectionString) => services
        .AddMiniboxPersistence<IdentityDbContext>(connectionString)
        .AddSingleton<IIntegrationEventMapper, IdentityIntegrationEvents>()
        .AddScoped<IAccountRepository, AccountRepository>()
        // Auth:PhoneLogin (mặc định tắt, spec §3.1/OPEN-07).
        .AddSingleton(sp => new LoginFeatures(bool.TryParse(sp.GetRequiredService<IConfiguration>()["Auth:PhoneLogin"], out var phone) && phone))
        .AddScoped<ILoginThrottleRepository, LoginThrottleRepository>()
        .AddScoped<IRefreshTokenRepository, RefreshTokenRepository>()
        .AddScoped<IRoleRepository, RoleRepository>()
        .AddScoped<IPermissionReadService, PermissionReadService>()
        .AddScoped<IAccountPreferencesReadService, AccountPreferencesReadService>()
        .AddSingleton<IPasswordHasher, Argon2idPasswordHasher>()
        .AddSingleton<IMfaSecretProtector>(sp => new AesGcmMfaSecretProtector(Convert.FromBase64String(
            sp.GetRequiredService<IConfiguration>()["Mfa:EncryptionKey"] ?? throw new InvalidOperationException("Thiếu cấu hình Mfa:EncryptionKey"))))
        .AddSingleton(sp => new SigningKeyRing(sp.GetRequiredService<TimeProvider>(), SigningKeyRing.DefaultPeriod))
        .AddSingleton<ISigningKeys>(sp => sp.GetRequiredService<SigningKeyRing>())
        .AddSingleton<IAccessTokenIssuer>(sp => new JwtAccessTokenIssuer(sp.GetRequiredService<SigningKeyRing>(), sp.GetRequiredService<TimeProvider>(),
            JwtAccessTokenIssuer.IssuerFrom(sp.GetRequiredService<IConfiguration>())));

    /// <summary>Đăng ký cổng email theo <c>Email:Provider</c>: <c>smtp</c> (mặc định; <c>Email:Smtp:Host</c>/<c>Port</c>, mặc định
    /// localhost:1025 = Mailpit dev; <c>Email:From</c>) hoặc <c>fake</c> (test); trang xác minh <c>Auth:EmailVerificationUrl</c> và trang đặt lại mật khẩu <c>Auth:PasswordResetUrl</c>.</summary>
    /// <param name="services">DI container.</param>
    /// <param name="configuration">Cấu hình.</param>
    /// <param name="production">Môi trường production: từ chối fake (spec §7.3).</param>
    /// <returns><paramref name="services"/>.</returns>
    /// <exception cref="InvalidOperationException">Provider lạ, hoặc <c>fake</c> ở production.</exception>
    public static IServiceCollection AddIdentityEmail(this IServiceCollection services, IConfiguration configuration, bool production)
    {
        services.AddSingleton(new EmailVerificationPage(
            (configuration["Auth:EmailVerificationUrl"] ?? "http://localhost:3000/xac-minh-email").TrimEnd('?')));
        services.AddSingleton(new PasswordResetPage(
            (configuration["Auth:PasswordResetUrl"] ?? "http://localhost:3000/dat-lai-mat-khau").TrimEnd('?')));
        return (configuration["Email:Provider"] ?? "smtp") switch
        {
            "smtp" => services.AddSingleton<IEmailSender>(new SmtpEmailSender(configuration["Email:Smtp:Host"] ?? "localhost",
                int.TryParse(configuration["Email:Smtp:Port"], out var port) ? port : 1025,
                configuration["Email:From"] ?? "Minibox <no-reply@minibox.local>")),
            "fake" when production => throw new InvalidOperationException("Email:Provider=fake bị cấm ở production (spec §7.3)."),
            "fake" => services.AddSingleton<FakeEmailSender>().AddSingleton<IEmailSender>(sp => sp.GetRequiredService<FakeEmailSender>()),
            var other => throw new InvalidOperationException($"Email:Provider không hỗ trợ: {other}"),
        };
    }

    /// <summary>Đăng ký provider đăng nhập xã hội theo <c>Auth:Social:Google:Provider</c> và <c>Auth:Social:Facebook:Provider</c>: bỏ trống = tắt,
    /// <c>google</c>/<c>facebook</c> = provider thật (cần <c>…:ClientId</c>, <c>…:ClientSecret</c>), <c>fake</c> = dev/test.</summary>
    /// <param name="services">DI container.</param>
    /// <param name="configuration">Cấu hình.</param>
    /// <param name="production">Môi trường production: từ chối khởi động nếu provider bật mà trỏ fake (spec §7.3).</param>
    /// <returns><paramref name="services"/>.</returns>
    /// <exception cref="InvalidOperationException">Provider lạ, thiếu client id/secret, hoặc <c>fake</c> ở production.</exception>
    public static IServiceCollection AddIdentitySocialLogin(this IServiceCollection services, IConfiguration configuration, bool production)
    {
        HttpClient? http = null;
        foreach (var (section, name) in new[] { ("Google", "google"), ("Facebook", "facebook") })
        {
            var prefix = $"Auth:Social:{section}";
            var provider = configuration[$"{prefix}:Provider"];
            if (string.IsNullOrEmpty(provider))
                continue;
            if (provider == "fake")
            {
                if (production)
                    throw new InvalidOperationException($"{prefix}:Provider=fake bị cấm ở production (spec §7.3).");
                services.AddSingleton<IExternalIdentityProvider>(new FakeExternalIdentityProvider(name));
                continue;
            }
            if (provider != name)
                throw new InvalidOperationException($"{prefix}:Provider không hỗ trợ: {provider}");
            var clientId = configuration[$"{prefix}:ClientId"] is { Length: > 0 } id ? id : throw new InvalidOperationException($"Thiếu {prefix}:ClientId");
            var secret = configuration[$"{prefix}:ClientSecret"] is { Length: > 0 } s ? s : throw new InvalidOperationException($"Thiếu {prefix}:ClientSecret");
            http ??= new HttpClient { Timeout = TimeSpan.FromSeconds(10) };
            services.AddSingleton<IExternalIdentityProvider>(name == "google"
                ? new GoogleIdentityProvider(http, clientId, secret)
                : new FacebookIdentityProvider(http, clientId, secret));
        }
        return services;
    }
}
