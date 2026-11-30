using System.Net.Http.Headers;
using System.Net.Http.Json;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using Minibox.Identity.Application.Abstractions;

namespace Minibox.Identity.Infrastructure.Integrations.Social;

/// <summary>Google OpenID Connect: đổi code + PKCE verifier ở endpoint token, đọc <c>sub</c>/<c>email</c>/<c>email_verified</c> từ userinfo.</summary>
/// <param name="http">HttpClient có timeout (dùng chung, singleton).</param>
/// <param name="clientId">OAuth client id của app Google theo môi trường.</param>
/// <param name="clientSecret">OAuth client secret (Docker secret).</param>
/// <remarks>Danh tính lấy từ userinfo qua TLS tới Google nên không cần tự kiểm chữ ký id_token.
/// ponytail: chỉ timeout, chưa circuit breaker — lỗi thì khách thử lại; thêm khi provider chập chờn thật. Không retry: code dùng một lần.</remarks>
public sealed class GoogleIdentityProvider(HttpClient http, string clientId, string clientSecret) : IExternalIdentityProvider
{
    /// <inheritdoc/>
    public string Name => "google";

    /// <inheritdoc/>
    public Task<ExternalIdentity?> ExchangeAsync(string code, string codeVerifier, string redirectUri, CancellationToken cancellationToken = default) =>
        OAuth.ExchangeAsync(http, "https://oauth2.googleapis.com/token", new()
        {
            ["grant_type"] = "authorization_code", ["code"] = code, ["code_verifier"] = codeVerifier, ["redirect_uri"] = redirectUri,
            ["client_id"] = clientId, ["client_secret"] = clientSecret,
        }, "https://openidconnect.googleapis.com/v1/userinfo", async content =>
            await content.ReadFromJsonAsync<GoogleUser>(cancellationToken) is { Sub.Length: > 0 } u ? new ExternalIdentity(u.Sub, u.Email, u.EmailVerified) : null,
            cancellationToken);

    sealed record GoogleUser(string Sub, string? Email, [property: JsonPropertyName("email_verified")] bool EmailVerified);
}

/// <summary>Facebook Login: đổi code + PKCE verifier lấy access token, đọc <c>id</c>/<c>email</c> từ Graph API <c>/me</c>.</summary>
/// <param name="http">HttpClient có timeout (dùng chung, singleton).</param>
/// <param name="clientId">App id Facebook theo môi trường.</param>
/// <param name="clientSecret">App secret (Docker secret).</param>
/// <remarks>Graph API chỉ trả email chính đã xác nhận của tài khoản nên coi email trả về là đã xác minh.</remarks>
public sealed class FacebookIdentityProvider(HttpClient http, string clientId, string clientSecret) : IExternalIdentityProvider
{
    const string Graph = "https://graph.facebook.com/v21.0";

    /// <inheritdoc/>
    public string Name => "facebook";

    /// <inheritdoc/>
    public Task<ExternalIdentity?> ExchangeAsync(string code, string codeVerifier, string redirectUri, CancellationToken cancellationToken = default) =>
        OAuth.ExchangeAsync(http, $"{Graph}/oauth/access_token", new()
        {
            ["code"] = code, ["code_verifier"] = codeVerifier, ["redirect_uri"] = redirectUri, ["client_id"] = clientId, ["client_secret"] = clientSecret,
        }, $"{Graph}/me?fields=id,email", async content =>
            await content.ReadFromJsonAsync<FacebookUser>(cancellationToken) is { Id.Length: > 0 } u ? new ExternalIdentity(u.Id, u.Email, u.Email is not null) : null,
            cancellationToken);

    sealed record FacebookUser(string Id, string? Email);
}

/// <summary>Luồng chung: POST form tới endpoint token, lấy <c>access_token</c>, GET thông tin người dùng bằng Bearer.</summary>
static class OAuth
{
    internal static async Task<ExternalIdentity?> ExchangeAsync(HttpClient http, string tokenUrl, Dictionary<string, string> form, string userUrl,
        Func<HttpContent, Task<ExternalIdentity?>> readUser, CancellationToken cancellationToken)
    {
        try
        {
            using var token = await http.PostAsync(tokenUrl, new FormUrlEncodedContent(form), cancellationToken);
            if (!token.IsSuccessStatusCode || await token.Content.ReadFromJsonAsync<TokenJson>(cancellationToken) is not { AccessToken.Length: > 0 } t)
                return null;
            using var request = new HttpRequestMessage(HttpMethod.Get, userUrl);
            request.Headers.Authorization = new AuthenticationHeaderValue("Bearer", t.AccessToken);
            using var user = await http.SendAsync(request, cancellationToken);
            return user.IsSuccessStatusCode ? await readUser(user.Content) : null;
        }
        catch (Exception e) when (e is HttpRequestException or JsonException || (e is TaskCanceledException && !cancellationToken.IsCancellationRequested))
        {
            return null;
        }
    }

    sealed record TokenJson([property: JsonPropertyName("access_token")] string AccessToken);
}

/// <summary>Fake provider cho dev/test: code do <see cref="Code"/> dựng, tự mang danh tính và PKCE challenge; kiểm verifier như provider thật.
/// Production từ chối khởi động với fake (spec §7.3).</summary>
/// <param name="name">Mã provider mà fake đóng vai.</param>
public sealed class FakeExternalIdentityProvider(string name) : IExternalIdentityProvider
{
    /// <inheritdoc/>
    public string Name => name;

    /// <summary>Dựng code giả như provider trả sau khi người dùng đồng ý.</summary>
    /// <param name="subject">Id người dùng phía provider.</param>
    /// <param name="email">Email, hoặc <c>null</c>.</param>
    /// <param name="codeVerifier">PKCE verifier mà BFF sẽ gửi kèm (code lưu challenge S256 của nó).</param>
    /// <param name="emailVerified">Provider có khẳng định email đã xác minh.</param>
    /// <returns>Code dạng <c>fake.&lt;base64url JSON&gt;</c>.</returns>
    public static string Code(string subject, string? email, string codeVerifier, bool emailVerified = true) =>
        "fake." + Base64Url(JsonSerializer.SerializeToUtf8Bytes(new FakeCode(subject, email, emailVerified, Challenge(codeVerifier))));

    /// <summary>Tính PKCE code challenge S256.</summary>
    /// <param name="codeVerifier">Verifier.</param>
    /// <returns>base64url(SHA-256(verifier)).</returns>
    public static string Challenge(string codeVerifier) => Base64Url(SHA256.HashData(Encoding.ASCII.GetBytes(codeVerifier)));

    /// <inheritdoc/>
    public Task<ExternalIdentity?> ExchangeAsync(string code, string codeVerifier, string redirectUri, CancellationToken cancellationToken = default)
    {
        FakeCode? data = null;
        if (code.StartsWith("fake.", StringComparison.Ordinal))
            try
            {
                var payload = code[5..].Replace('-', '+').Replace('_', '/');
                data = JsonSerializer.Deserialize<FakeCode>(Convert.FromBase64String(payload.PadRight(payload.Length + (4 - payload.Length % 4) % 4, '=')));
            }
            catch (Exception e) when (e is FormatException or JsonException)
            {
            }
        return Task.FromResult(data is { Subject.Length: > 0 } && data.Challenge == Challenge(codeVerifier)
            ? new ExternalIdentity(data.Subject, data.Email, data.EmailVerified)
            : null);
    }

    static string Base64Url(byte[] bytes) => Convert.ToBase64String(bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_');

    sealed record FakeCode(string Subject, string? Email, bool EmailVerified, string Challenge);
}
