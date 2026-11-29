using System.Net;
using Amazon.Runtime;
using Amazon.S3;
using Amazon.S3.Model;
using Minibox.BuildingBlocks.Application.Storage;

namespace Minibox.BuildingBlocks.Infrastructure.Storage;

/// <summary>Cấu hình kho S3 của service (mục <c>Storage</c>).</summary>
/// <param name="ServiceUrl">Địa chỉ S3 nội bộ service gọi, vd <c>http://infra-seaweedfs:8333</c>.</param>
/// <param name="PublicUrl">Địa chỉ trình duyệt dùng cho presigned URL (chữ ký gắn host); <c>null</c> = <paramref name="ServiceUrl"/>.</param>
/// <param name="AccessKey">Access key chỉ có quyền trên bucket của service.</param>
/// <param name="SecretKey">Secret key (Docker secret <c>Storage__SecretKey</c>).</param>
public sealed record ObjectStorageOptions(string ServiceUrl, string? PublicUrl, string AccessKey, string SecretKey);

/// <summary>Kho object trên SeaweedFS/S3 bằng AWSSDK.S3 (path-style).</summary>
public sealed class S3ObjectStorage : IObjectStorage, IDisposable
{
    readonly AmazonS3Client _s3;
    readonly AmazonS3Client _presigner;
    readonly Protocol _publicProtocol;

    /// <summary>Tạo client gọi nội bộ và client ký URL theo địa chỉ công khai (ký URL không gọi mạng).</summary>
    /// <param name="options">Cấu hình.</param>
    public S3ObjectStorage(ObjectStorageOptions options)
    {
        var credentials = new BasicAWSCredentials(options.AccessKey, options.SecretKey);
        var publicUrl = options.PublicUrl ?? options.ServiceUrl;
        _s3 = new AmazonS3Client(credentials, Config(options.ServiceUrl));
        _presigner = new AmazonS3Client(credentials, Config(publicUrl));
        _publicProtocol = publicUrl.StartsWith("https:", StringComparison.OrdinalIgnoreCase) ? Protocol.HTTPS : Protocol.HTTP;
    }

    // SeaweedFS: path-style, region giả; chỉ tính checksum khi API bắt buộc (presigned PUT không kèm header checksum).
    static AmazonS3Config Config(string url) => new()
    {
        ServiceURL = url,
        ForcePathStyle = true,
        AuthenticationRegion = "us-east-1",
        RequestChecksumCalculation = RequestChecksumCalculation.WHEN_REQUIRED,
        ResponseChecksumValidation = ResponseChecksumValidation.WHEN_REQUIRED,
    };

    /// <inheritdoc/>
    public async Task<Uri> PresignPutAsync(string bucket, string key, string contentType, DateTimeOffset expiresAt, CancellationToken cancellationToken = default) =>
        new(await _presigner.GetPreSignedURLAsync(new GetPreSignedUrlRequest
        {
            BucketName = bucket,
            Key = key,
            Verb = HttpVerb.PUT,
            ContentType = contentType,
            Expires = expiresAt.UtcDateTime,
            Protocol = _publicProtocol,
        }));

    /// <inheritdoc/>
    public async Task<long?> SizeAsync(string bucket, string key, CancellationToken cancellationToken = default)
    {
        try
        {
            return (await _s3.GetObjectMetadataAsync(bucket, key, cancellationToken)).ContentLength;
        }
        catch (AmazonS3Exception e) when (e.StatusCode == HttpStatusCode.NotFound)
        {
            return null;
        }
    }

    /// <inheritdoc/>
    public async Task<Stream> OpenReadAsync(string bucket, string key, CancellationToken cancellationToken = default) =>
        (await _s3.GetObjectAsync(bucket, key, cancellationToken)).ResponseStream;

    /// <inheritdoc/>
    public async Task MoveAsync(string bucket, string fromKey, string toKey, CancellationToken cancellationToken = default)
    {
        await _s3.CopyObjectAsync(bucket, fromKey, bucket, toKey, cancellationToken);
        await _s3.DeleteObjectAsync(bucket, fromKey, cancellationToken);
    }

    /// <inheritdoc/>
    public async Task PutAsync(string bucket, string key, byte[] content, string contentType, CancellationToken cancellationToken = default)
    {
        using var body = new MemoryStream(content, writable: false);
        await _s3.PutObjectAsync(new PutObjectRequest { BucketName = bucket, Key = key, InputStream = body, ContentType = contentType }, cancellationToken);
    }

    /// <inheritdoc/>
    public Task DeleteAsync(string bucket, string key, CancellationToken cancellationToken = default) =>
        _s3.DeleteObjectAsync(bucket, key, cancellationToken);

    /// <inheritdoc/>
    public void Dispose()
    {
        _s3.Dispose();
        _presigner.Dispose();
    }
}
