using System.Net;
using System.Net.Http.Headers;
using System.Net.Sockets;
using System.Security.Cryptography;
using System.Text;
using DotNet.Testcontainers.Builders;
using DotNet.Testcontainers.Containers;
using Minibox.BuildingBlocks.Application.Storage;
using Minibox.BuildingBlocks.Infrastructure.Storage;

namespace Minibox.BuildingBlocks.Infrastructure.Tests;

/// <summary>SeaweedFS tạm (cùng image với deploy/compose.yaml), dùng chung cho cả lớp test.</summary>
public sealed class SeaweedFsFixture : IAsyncLifetime
{
    public const string Bucket = "test-files";

    public IContainer Container { get; } = new ContainerBuilder("chrislusf/seaweedfs:4.55")
        .WithCommand("server", "-dir=/data", "-s3", "-s3.port=8333")
        .WithPortBinding(8333, true)
        .WithWaitStrategy(Wait.ForUnixContainer().UntilHttpRequestIsSucceeded(r => r.ForPort(8333).ForPath("/healthz")))
        .Build();

    public string Url => $"http://{Container.Hostname}:{Container.GetMappedPublicPort(8333)}";

    public async ValueTask InitializeAsync()
    {
        await Container.StartAsync();
        // SeaweedFS chưa cấu hình identity: S3 không kiểm chữ ký, tạo bucket bằng PUT trần.
        using var http = new HttpClient();
        var deadline = DateTime.UtcNow.AddSeconds(60);
        while ((await http.PutAsync($"{Url}/{Bucket}", null)).StatusCode is not (HttpStatusCode.OK or HttpStatusCode.Conflict) && DateTime.UtcNow < deadline)
            await Task.Delay(500);
    }

    public async ValueTask DisposeAsync() => await Container.DisposeAsync();
}

public sealed class StorageTests(SeaweedFsFixture seaweed) : IClassFixture<SeaweedFsFixture>
{
    static CancellationToken Ct => TestContext.Current.CancellationToken;
    const string Bucket = SeaweedFsFixture.Bucket;

    S3ObjectStorage Storage() => new(new ObjectStorageOptions(seaweed.Url, null, "test", "test"));

    static byte[] Stl(string header = "minibox")
    {
        var bytes = new byte[84 + 50 * 2];
        Encoding.ASCII.GetBytes(header).CopyTo(bytes, 0);
        BitConverter.GetBytes(2u).CopyTo(bytes, 80);
        return bytes;
    }

    const string Eicar = @"X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*";

    static async Task Put(Uri url, byte[] content, string contentType)
    {
        using var http = new HttpClient();
        using var body = new ByteArrayContent(content);
        body.Headers.ContentType = new MediaTypeHeaderValue(contentType);
        Assert.Equal(HttpStatusCode.OK, (await http.PutAsync(url, body, Ct)).StatusCode);
    }

    async Task<(QuarantinedFile File, S3ObjectStorage Storage)> Upload(byte[] content, string kind = "stl", long? declared = null)
    {
        var storage = Storage();
        var id = Guid.CreateVersion7();
        var file = new QuarantinedFile(Bucket, $"quarantine/{id}", $"files/{id}", kind, declared ?? content.Length);
        var url = await storage.PresignPutAsync(Bucket, file.QuarantineKey, "model/stl", DateTimeOffset.UtcNow.AddMinutes(5), Ct);
        Assert.Contains($"/{Bucket}/quarantine/{id}", url.ToString());
        Assert.Contains("X-Amz-Signature=", url.Query);
        await Put(url, content, "model/stl");
        return (file, storage);
    }

    [Fact(DisplayName = "Presigned PUT vào quarantine/ rồi kiểm đạt: chuyển sang key dùng được, SHA-256 đúng, quarantine không còn")]
    public async Task presigned_put_then_inspect_accepts_clean_file()
    {
        var content = Stl();
        var (file, storage) = await Upload(content);
        Assert.Equal(content.Length, await storage.SizeAsync(Bucket, file.QuarantineKey, Ct));

        var outcome = await new QuarantineInspector(storage, new FakeMalwareScanner()).InspectAsync(file, Ct);

        Assert.True(outcome.Accepted);
        Assert.Equal(Convert.ToHexStringLower(SHA256.HashData(content)), outcome.Sha256);
        Assert.Null(await storage.SizeAsync(Bucket, file.QuarantineKey, Ct));
        Assert.Equal(content.Length, await storage.SizeAsync(Bucket, file.ReadyKey, Ct));

        // Giao lại message sau khi đã chuyển: kiểm lại bản ở key dùng được, vẫn đạt.
        Assert.Equal(outcome, await new QuarantineInspector(storage, new FakeMalwareScanner()).InspectAsync(file, Ct));
    }

    [Theory(DisplayName = "Kiểm không đạt (mã độc, sai định dạng thật, sai dung lượng khai): từ chối, xoá file, không có ở key dùng được")]
    [InlineData("infected")]
    [InlineData("format_mismatch")]
    [InlineData("size_mismatch")]
    public async Task inspect_rejects_and_deletes(string reason)
    {
        var (file, storage) = reason switch
        {
            "infected" => await Upload(Stl(Eicar)),
            "format_mismatch" => await Upload("MZ not a model"u8.ToArray()),
            _ => await Upload(Stl(), declared: 10),
        };

        var outcome = await new QuarantineInspector(storage, new FakeMalwareScanner()).InspectAsync(file, Ct);

        Assert.Equal(reason, outcome.RejectReason);
        Assert.Null(await storage.SizeAsync(Bucket, file.QuarantineKey, Ct));
        Assert.Null(await storage.SizeAsync(Bucket, file.ReadyKey, Ct));
    }

    // Client PUT đè quarantine/ (presigned URL còn hạn) đúng lúc đang quét.
    sealed class OverwriteWhileScanning(Func<Task> overwrite) : IMalwareScanner
    {
        public async Task<ScanVerdict> ScanAsync(Stream content, CancellationToken cancellationToken = default)
        {
            await overwrite();
            return await new FakeMalwareScanner().ScanAsync(content, cancellationToken);
        }
    }

    [Fact(DisplayName = "PUT đè quarantine/ giữa lúc quét không lọt vào key dùng được: bản ở files/ đúng là bản đã quét, SHA-256 khớp")]
    public async Task overwrite_during_scan_does_not_reach_ready_key()
    {
        var storage = Storage();
        var id = Guid.CreateVersion7();
        var clean = Stl();
        var file = new QuarantinedFile(Bucket, $"quarantine/{id}", $"files/{id}", "stl", clean.Length);
        var url = await storage.PresignPutAsync(Bucket, file.QuarantineKey, "model/stl", DateTimeOffset.UtcNow.AddMinutes(5), Ct);
        await Put(url, clean, "model/stl");

        var outcome = await new QuarantineInspector(storage, new OverwriteWhileScanning(() => Put(url, Stl(Eicar), "model/stl"))).InspectAsync(file, Ct);

        Assert.Equal(Convert.ToHexStringLower(SHA256.HashData(clean)), outcome.Sha256);
        await using var ready = await storage.OpenReadAsync(Bucket, file.ReadyKey, Ct);
        var stored = new MemoryStream();
        await ready.CopyToAsync(stored, Ct);
        Assert.Equal(clean, stored.ToArray());
    }

    [Fact(DisplayName = "Client chưa PUT: từ chối 'missing'")]
    public async Task inspect_missing_file()
    {
        var id = Guid.CreateVersion7();
        var outcome = await new QuarantineInspector(Storage(), new FakeMalwareScanner())
            .InspectAsync(new QuarantinedFile(Bucket, $"quarantine/{id}", $"files/{id}", "stl", 10), Ct);
        Assert.Equal(QuarantineInspector.RejectMissing, outcome.RejectReason);
    }

    // clamd giả: nhận lệnh zINSTREAM + các khối, trả lời như clamd thật.
    static async Task<(int Port, Task<byte[]> Received)> FakeClamd(string reply)
    {
        var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        var received = Task.Run(async () =>
        {
            using var client = await listener.AcceptTcpClientAsync(Ct);
            await using var net = client.GetStream();
            var command = new byte[10];
            await net.ReadExactlyAsync(command, Ct);
            Assert.Equal("zINSTREAM\0"u8.ToArray(), command);
            var data = new MemoryStream();
            var length = new byte[4];
            while (true)
            {
                await net.ReadExactlyAsync(length, Ct);
                var n = System.Buffers.Binary.BinaryPrimitives.ReadInt32BigEndian(length);
                if (n == 0) break;
                var chunk = new byte[n];
                await net.ReadExactlyAsync(chunk, Ct);
                data.Write(chunk);
            }
            await net.WriteAsync(Encoding.ASCII.GetBytes(reply + "\0"), Ct);
            listener.Stop();
            return data.ToArray();
        });
        return (((IPEndPoint)listener.LocalEndpoint).Port, received);
    }

    [Theory(DisplayName = "ClamAvScanner nói đúng giao thức INSTREAM (nhiều khối) và đọc kết quả OK/FOUND")]
    [InlineData("stream: OK", true, null)]
    [InlineData("stream: Win.Test.EICAR_HDB-1 FOUND", false, "Win.Test.EICAR_HDB-1")]
    public async Task clamav_instream_protocol(string reply, bool clean, string? signature)
    {
        var content = RandomNumberGenerator.GetBytes(150_000); // > 2 khối 64 KiB
        var (port, received) = await FakeClamd(reply);

        var verdict = await new ClamAvScanner("127.0.0.1", port).ScanAsync(new MemoryStream(content), Ct);

        Assert.Equal(new ScanVerdict(clean, signature), verdict);
        Assert.Equal(content, await received);
    }

    [Fact(DisplayName = "ClamAvScanner: clamd trả ERROR thì ném IOException (lỗi hạ tầng, thử lại sau)")]
    public void clamav_error_throws() =>
        Assert.Throws<IOException>(() => ClamAvScanner.Parse("INSTREAM size limit exceeded. ERROR"));
}
